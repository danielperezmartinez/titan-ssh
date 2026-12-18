//go:build unix

package clip

import (
	"github.com/danielperezmartinez/titan-ssh/agent/internal/portal"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/protocol"
)

// Portal is the clipboard of a remote desktop session of the portal, or of
// Mutter's own (GNOME).
func Portal(c *portal.Clipboard) Backend { return portalBackend{c} }

type portalBackend struct{ c *portal.Clipboard }

func (p portalBackend) ShareClipboard(u User) error {
	return p.c.Share(portal.ClipUser{
		MaxText: protocol.MaxClipText, MaxImage: protocol.MaxClipImage,
		Want: func(image bool) bool { return u.Want(kindOf(image)) },
		Got:  func(image bool, data []byte, whole bool) { u.Got(kindOf(image), data, whole) },
	})
}

func (p portalBackend) OfferClipboard(kinds uint8, read func(kind uint8) []byte) error {
	return p.c.Offer(kinds&protocol.ClipText != 0, kinds&protocol.ClipImage != 0,
		func(image bool) []byte { return read(kindOf(image)) })
}

func kindOf(image bool) uint8 {
	if image {
		return protocol.ClipImage
	}
	return protocol.ClipText
}
