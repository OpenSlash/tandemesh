package main

import "golang.org/x/sys/windows/registry"

func windowsLocale() string {
	key, err := registry.OpenKey(registry.CURRENT_USER, `Control Panel\International`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer key.Close()
	name, _, err := key.GetStringValue("LocaleName")
	if err != nil {
		return ""
	}
	return name
}
