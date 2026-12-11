package platform

import (
	"os/exec"
	"testing"
)

func TestHoldForks_LetsAProgramStartMeanwhile(t *testing.T) {
	t.Parallel()

	release := holdForks()
	defer release()

	command, err := exec.LookPath("cmd")
	if err != nil {
		t.Fatalf("find cmd: %v", err)
	}

	if err := exec.Command(command, "/c", "exit", "0").Run(); err != nil {
		t.Errorf("start a program while holdForks holds, on Windows = %v, want it to start: nothing holds there", err)
	}
}
