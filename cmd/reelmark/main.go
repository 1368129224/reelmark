// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/1368129224/reelmark/internal/auth"
	"github.com/1368129224/reelmark/internal/config"
	"github.com/1368129224/reelmark/internal/store"
	"github.com/1368129224/reelmark/internal/web"
)

var version = "dev"

func main() {
	if err := run(); err != nil {
		log.Printf("reelmark: %v", err)
		os.Exit(1)
	}
}

func run() error {
	var configPath, dataDir, cacheDir, listenOverride, setPassword, webDir string
	var health, apiOnly bool
	defCfg := os.Getenv("REELMARK_CONFIG")
	if defCfg == "" {
		defCfg = "./config/config.toml"
	}
	defData := os.Getenv("REELMARK_DATA")
	if defData == "" {
		defData = "./data"
	}
	defAPIOnly := strings.EqualFold(os.Getenv("REELMARK_API_ONLY"), "true") || os.Getenv("REELMARK_API_ONLY") == "1"
	defWebDir := os.Getenv("REELMARK_WEB_DIR")
	flag.StringVar(&configPath, "config", defCfg, "配置文件路径")
	flag.StringVar(&dataDir, "data", defData, "数据目录")
	flag.StringVar(&listenOverride, "addr", "", "覆盖监听地址")
	cacheDir = os.Getenv("REELMARK_CACHE")
	flag.StringVar(&setPassword, "set-password", "", "设置密码后退出（也可写 环境变量 REELMARK_SET_PASSWORD）")
	flag.BoolVar(&health, "health", false, "检查健康接口后退出")
	flag.BoolVar(&apiOnly, "api-only", defAPIOnly, "仅启动纯后端 API 模式，不托管 Web 前端（也可设 REELMARK_API_ONLY=1）")
	flag.StringVar(&webDir, "web-dir", defWebDir, "外挂静态 Web 前端目录，留空使用内嵌前端（也可设 REELMARK_WEB_DIR）")
	flag.Parse()
	if setPassword == "" {
		setPassword = os.Getenv("REELMARK_SET_PASSWORD")
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	cfg, err := config.LoadOrCreate(configPath)
	if err != nil {
		return err
	}
	if listenOverride != "" {
		cfg.Server.Listen = listenOverride
	}
	if setPassword != "" {
		hash, err := auth.HashPassword(setPassword)
		if err != nil {
			return err
		}
		cfg.Auth.PasswordHash = hash
	}
	if setPassword != "" || !strings.HasPrefix(cfg.Auth.PasswordHash, "$argon2id$") {
		if err := config.Save(configPath, cfg); err != nil {
			return err
		}
		if setPassword != "" {
			fmt.Println("密码已写入配置")
			return nil
		}
		return errors.New("尚未设置密码：请先运行 reelmark -config " + configPath + " -set-password <密码>")
	}
	if health {
		c := cfg.Server.Listen
		if strings.HasPrefix(c, ":") {
			c = "127.0.0.1" + c
		} else if strings.HasPrefix(c, "0.0.0.0:") {
			c = "127.0.0.1" + strings.TrimPrefix(c, "0.0.0.0")
		} else if strings.HasPrefix(c, "[::]:") {
			c = "127.0.0.1:" + strings.TrimPrefix(c, "[::]:")
		}
		resp, err := http.Get("http://" + c + cfg.Server.BaseURL + "/healthz")
		if err != nil {
			return err
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("health status %d", resp.StatusCode)
		}
		return nil
	}

	db, err := store.Open(filepath.Join(dataDir, "reelmark.db"))
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	srv, err := web.New(web.Options{
		ConfigPath: configPath, DataDir: dataDir, CacheDir: cacheDir, Version: version,
		APIOnly: apiOnly, WebDir: webDir,
	}, db, cfg)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	defer srv.Close()
	srv.StartBackground(ctx)
	httpSrv := &http.Server{
		Addr: cfg.Server.Listen, Handler: srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shCtx)
	}()
	mode := "full"
	if apiOnly {
		mode = "api-only"
	} else if webDir != "" {
		mode = "web-dir:" + webDir
	}
	log.Printf("reelmark %s listening on %s (mode=%s)", version, cfg.Server.Listen, mode)
	err = httpSrv.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
