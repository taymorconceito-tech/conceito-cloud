package tailnet

import (
	"fmt"
	"net"
	"strings"

	"tailscale.com/net/netmon"
)

// Uma interface por linha: "nome índice mtu ativa broadcast loopback pontoAPonto multicast|ip/prefixo ip/prefixo".
func lerInterfaces(texto string) ([]netmon.Interface, error) {
	var todas []netmon.Interface
	for linha := range strings.Lines(texto) {
		dados, ips, _ := strings.Cut(strings.TrimSpace(linha), "|")
		if dados == "" {
			continue
		}
		i := net.Interface{}
		var ativa, broadcast, loopback, ponto, multicast bool
		if _, err := fmt.Sscan(dados, &i.Name, &i.Index, &i.MTU, &ativa, &broadcast, &loopback, &ponto, &multicast); err != nil {
			return nil, fmt.Errorf("interface de rede %q: %w", linha, err)
		}
		for flag, tem := range map[net.Flags]bool{
			net.FlagUp | net.FlagRunning: ativa, net.FlagBroadcast: broadcast, net.FlagLoopback: loopback,
			net.FlagPointToPoint: ponto, net.FlagMulticast: multicast,
		} {
			if tem {
				i.Flags |= flag
			}
		}
		n := netmon.Interface{Interface: &i, AltAddrs: []net.Addr{}}
		for _, s := range strings.Fields(ips) {
			if ip, rede, err := net.ParseCIDR(s); err == nil {
				n.AltAddrs = append(n.AltAddrs, &net.IPNet{IP: ip, Mask: rede.Mask})
			}
		}
		todas = append(todas, n)
	}
	return todas, nil
}
