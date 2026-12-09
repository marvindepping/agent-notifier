//go:build darwin

package main

import (
	"fmt"

	"github.com/marvindepping/agent-notifier/internal/app"
	"github.com/marvindepping/agent-notifier/internal/logx"
	"github.com/marvindepping/agent-notifier/internal/macapp"
	"github.com/marvindepping/agent-notifier/internal/macbundle"
	"github.com/marvindepping/agent-notifier/internal/spool"
)

func onClick(token string) {
	if err := app.Click(token); err != nil {
		logx.Printf("click: %v", err)
	}
}

// bundleClickLaunch handles the launch of Agent Notifier.app by a notification click.
func bundleClickLaunch() bool {
	if !macapp.Supported || !macbundle.InBundle() {
		return false
	}
	macapp.SetLogger(logx.Printf)
	macapp.WaitForClick(onClick)
	return true
}

// deliver posts a prepared notification from inside Agent Notifier.app.
func deliver(file string) error {
	var n macapp.Note
	if err := spool.Take(file, &n); err != nil {
		return err
	}
	macapp.SetLogger(logx.Printf)
	return macapp.Deliver(n, onClick)
}

func permission(ask bool) error {
	fmt.Println(macapp.Permission(ask))
	return nil
}
