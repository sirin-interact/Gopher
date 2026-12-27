package client

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/binary"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
)

const (
	signatureSize   = 256
	signatureBits   = 8 * signatureSize
	certificateSize = 512
	certificateLife = 48 * time.Hour
)

// chatKey signs the chat of all bots. The certificate that belongs to it is made up, because only Mojang can issue one.
var chatKey = sync.OnceValue(func() *rsa.PrivateKey {
	key, err := rsa.GenerateKey(rand.Reader, signatureBits)
	if err != nil {
		panic("client: chat key: " + err.Error())
	}
	return key
})

// introduceInPlay sends the key for signed chat, as clients with an account do right after joining.
func (b *Bot) introduceInPlay() {
	if !b.online {
		return
	}
	public, err := x509.MarshalPKIXPublicKey(&chatKey().PublicKey)
	if err != nil {
		panic("client: chat key: " + err.Error())
	}
	var session [16]byte
	rand.Read(session[:])
	b.send("chat_session_update", func(w *wire.Writer) {
		w.UUID(session)
		w.I64(time.Now().Add(certificateLife).UnixMilli())
		w.Bytes(public)
		w.Bytes(make([]byte, certificateSize))
	})
}

// messageSignature has the form of a signature that a client sends with its messages. It does not cover what Mojang's would.
func messageSignature(text string, at, salt int64) []byte {
	h := sha256.New()
	h.Write(binary.BigEndian.AppendUint64(binary.BigEndian.AppendUint64(nil, uint64(at)), uint64(salt)))
	h.Write([]byte(text))
	s, err := rsa.SignPKCS1v15(nil, chatKey(), crypto.SHA256, h.Sum(nil))
	if err != nil {
		panic("client: chat signature: " + err.Error())
	}
	return s
}
