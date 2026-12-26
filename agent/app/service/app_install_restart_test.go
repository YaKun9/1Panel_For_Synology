package service

import (
	"errors"
	"testing"

	"github.com/1Panel-dev/1Panel/agent/app/model"
	"github.com/1Panel-dev/1Panel/agent/constant"
)

func TestRestartWaitingAppRetry(t *testing.T) {
	install := model.AppInstall{Name: "example", Status: constant.StatusWaitingRestart}
	upErr := errors.New("compose failed")
	up := func(path string, _ ...string) (string, error) {
		if path != install.GetComposePath() {
			t.Fatalf("unexpected compose path %q", path)
		}
		return "", upErr
	}
	var saved model.AppInstall
	save := func(app *model.AppInstall, matchUpdatedAt bool) error {
		if !matchUpdatedAt {
			t.Fatal("status write must match the original update time")
		}
		saved = *app
		return nil
	}
	if err := restartWaitingApp(&install, up, save); !errors.Is(err, upErr) {
		t.Fatalf("missing compose error: %v", err)
	}
	if saved.Status != constant.StatusWaitingRestart || saved.Message != upErr.Error() {
		t.Fatalf("failed restart saved %q with %q", saved.Status, saved.Message)
	}
	upErr = nil
	if err := restartWaitingApp(&install, up, save); err != nil {
		t.Fatal(err)
	}
	if saved.Status != constant.StatusRunning || saved.Message != "" {
		t.Fatalf("retry saved %q with %q", saved.Status, saved.Message)
	}
}

func TestRestartWaitingAppStatusWriteFailure(t *testing.T) {
	saveErr := errors.New("status write failed")
	save := func(*model.AppInstall, bool) error { return saveErr }
	for _, upErr := range []error{nil, errors.New("compose failed")} {
		install := model.AppInstall{Status: constant.StatusWaitingRestart}
		up := func(string, ...string) (string, error) { return "", upErr }
		err := restartWaitingApp(&install, up, save)
		if !errors.Is(err, saveErr) || (upErr != nil && !errors.Is(err, upErr)) {
			t.Fatalf("lost error when compose returned %v: %v", upErr, err)
		}
	}
}
