package main

import (
	"os"

	sewp "github.com/justinwoo280/sing-ewp"
	"github.com/sagernet/sing-box/log"
	"github.com/spf13/cobra"
)

func init() {
	commandGenerate.AddCommand(commandGenerateEWPKeyPair)
}

var commandGenerateEWPKeyPair = &cobra.Command{
	Use:   "ewp-keypair",
	Short: "Generate EWP/v2.4 ECDSA P-384 signing identity key pair",
	Args:  cobra.NoArgs,
	Run: func(cmd *cobra.Command, args []string) {
		if err := generateEWPKeyPair(); err != nil {
			log.Fatal(err)
		}
	},
}

func generateEWPKeyPair() error {
	privateKey, publicKey, err := sewp.GenerateSigningIdentity()
	if err != nil {
		return err
	}
	// GenerateSigningIdentity returns base64-encoded PKCS#8 and PKIX DER.
	// Use the configuration field names so the output can be copied directly
	// into an EWP inbound/outbound configuration pair.
	_, _ = os.Stdout.WriteString("SigningPrivateKey: " + privateKey + "\n")
	_, _ = os.Stdout.WriteString("ServerPublicKey: " + publicKey + "\n")
	return nil
}
