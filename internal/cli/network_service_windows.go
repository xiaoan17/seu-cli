//go:build windows

package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type windowsNetworkService struct{}

func newNetworkBackgroundService() (networkBackgroundService, error) {
	return windowsNetworkService{}, nil
}
func (windowsNetworkService) start(ctx context.Context, executable string) error {
	const taskName = "SEU-CLI-Network"
	previous, queryErr := networkServiceCommand(ctx, "schtasks.exe", "/Query", "/TN", taskName, "/XML")
	if queryErr != nil && !strings.Contains(strings.ToLower(queryErr.Error()), "cannot find") {
		return queryErr
	}
	_, err := networkServiceCommand(ctx, "schtasks.exe", "/Create", "/F", "/SC", "ONLOGON", "/TN", taskName, "/TR", `"`+executable+`" network _service-run`)
	if err == nil {
		_, err = networkServiceCommand(ctx, "schtasks.exe", "/Run", "/TN", taskName)
	}
	if err == nil {
		var status string
		status, err = (windowsNetworkService{}).status(ctx)
		if err == nil && taskSchedulerState(status) != "running" {
			err = errors.New("Task Scheduler did not start the network worker")
		}
	}
	if err == nil {
		return nil
	}
	rollbackErr := restoreWindowsNetworkTask(ctx, previous, queryErr == nil)
	return errors.Join(err, rollbackErr)
}

func restoreWindowsNetworkTask(ctx context.Context, previous string, existed bool) error {
	const taskName = "SEU-CLI-Network"
	if !existed {
		_, err := networkServiceCommand(context.WithoutCancel(ctx), "schtasks.exe", "/Delete", "/F", "/TN", taskName)
		return err
	}
	file, err := os.CreateTemp("", "seu-cli-network-*.xml")
	if err != nil {
		return err
	}
	name := file.Name()
	defer os.Remove(name)
	if _, err := file.WriteString(previous); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	_, err = networkServiceCommand(context.WithoutCancel(ctx), "schtasks.exe", "/Create", "/F", "/TN", taskName, "/XML", filepath.Clean(name))
	return err
}
func (windowsNetworkService) stop(ctx context.Context) error {
	state, err := (windowsNetworkService{}).status(ctx)
	if err != nil {
		return err
	}
	if state == "not registered" {
		return nil
	}
	if taskSchedulerState(state) == "running" {
		if _, err = networkServiceCommand(ctx, "schtasks.exe", "/End", "/TN", "SEU-CLI-Network"); err != nil {
			return err
		}
	}
	_, err = networkServiceCommand(ctx, "schtasks.exe", "/Delete", "/F", "/TN", "SEU-CLI-Network")
	return err
}
func (windowsNetworkService) status(ctx context.Context) (string, error) {
	output, err := networkServiceCommand(ctx, "schtasks.exe", "/Query", "/TN", "SEU-CLI-Network", "/FO", "LIST", "/V")
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "cannot find") {
			return "not registered", nil
		}
		return "", err
	}
	state := taskSchedulerState(output)
	if state == "" {
		return "", errors.New("could not determine whether the scheduled network worker is running")
	}
	return "registered, " + state, nil
}
