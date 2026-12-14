package tailnet

import "tailscale.com/net/netmon"

func guardarInterface(nome string) { netmon.UpdateLastKnownDefaultRouteInterface(nome) }
