package main

// The native fnOS package uses the shared executable with a fixed internal
// service entry point. Other deployments retain the historical listener.
const fnosServeCommand = "serve-fnos"

func isFnosLaunch(args []string) bool {
	return len(args) == 1 && args[0] == fnosServeCommand
}

func listenNetwork(fnos bool) string {
	if fnos {
		return "tcp4"
	}
	return "tcp"
}
