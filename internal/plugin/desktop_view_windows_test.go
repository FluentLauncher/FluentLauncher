//go:build windows

package plugin

import (
	"encoding/json"
	"testing"
)

func TestDesktopViewRequiresOwnWidgetAndAnExplicitAction(t *testing.T) {
	client := &Client{desktopWidget: true}
	verify := func(hwnd uintptr, pid uint32) bool { return hwnd == 42 && pid == 123 }
	call := func(method, payload string) bool {
		return client.interactiveRequest(method, json.RawMessage(payload), 123, verify)
	}
	const open = "host.view.open"
	const dashboard = `{"viewId":"dashboard","detached":true,"sourceWindow":42}`
	const settings = `{"viewId":"settings","detached":true,"sourceWindow":42}`
	if !call(open, dashboard) || !call(open, settings) {
		t.Fatal("desktop menu actions rejected")
	}
	for _, payload := range []string{
		`{"viewId":"dashboard","detached":true}`,
		`{"viewId":"settings","detached":false,"sourceWindow":42}`,
		`{"viewId":"dashboard","detached":true,"sourceWindow":43,"pid":123}`,
		`{"viewId":"settings","detached":true,"sourceWindow":42,"params":{"q":"x"}}`,
	} {
		if call(open, payload) {
			t.Errorf("unexpected activation for %s", payload)
		}
	}
	for _, method := range []string{"host.launcher.show", "host.context.selection", "host.shell.open", "host.dialogs.open"} {
		if call(method, dashboard) {
			t.Errorf("desktop action leaked to %s", method)
		}
	}
	client.querying.Store(true)
	if call(open, dashboard) {
		t.Fatal("a query opened a desktop view")
	}
	client.querying.Store(false)
	client.desktopWidget = false
	if call(open, settings) {
		t.Fatal("non-widget plugin opened a background view")
	}
	client.interactiveCount.Add(1)
	if !call(open, `{"viewId":"settings"}`) {
		t.Fatal("ordinary interactive view rejected")
	}
}
