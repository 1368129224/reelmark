// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

//go:build !unix

package transcode

import "os/exec"

func setupProcGroup(_ *exec.Cmd) {}
func pauseProc(_ *exec.Cmd)      {}
func resumeProc(_ *exec.Cmd)     {}

func killProcGroup(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Kill()
}
