package main

// inheritLoginShellPath is a no-op: Windows services and logon tasks get
// the user's full PATH.
func inheritLoginShellPath() error { return nil }
