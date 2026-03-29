package cmd

import (
	"fmt"
	"os"

	"github.com/dlgauss/dlsh/internal/crypto"
	"github.com/dlgauss/dlsh/internal/db"

	"github.com/spf13/cobra"
	"golang.org/x/term"
)

func init() {
	rootCmd.AddCommand(passwdCmd)
}

var passwdCmd = &cobra.Command{
	Use:   "passwd",
	Short: "Change master password",
	RunE: func(cmd *cobra.Command, args []string) error {
		if isFirstRun() {
			return fmt.Errorf("no database found — run 'dlsh' first to set up")
		}

		sp, err := saltPath()
		if err != nil {
			return err
		}
		dp, err := dbPath()
		if err != nil {
			return err
		}

		// Current password
		fmt.Fprint(os.Stderr, "Current password: ")
		currentPw, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return err
		}

		salt, err := crypto.LoadSalt(sp)
		if err != nil {
			return err
		}

		oldKey := crypto.DeriveKey(string(currentPw), salt)

		// Verify by opening
		store, err := db.Open(dp, oldKey)
		if err != nil {
			return fmt.Errorf("wrong password")
		}

		// New password
		fmt.Fprint(os.Stderr, "New password: ")
		newPw, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			store.Close()
			return err
		}

		fmt.Fprint(os.Stderr, "Confirm new password: ")
		confirmPw, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			store.Close()
			return err
		}

		if string(newPw) != string(confirmPw) {
			store.Close()
			return fmt.Errorf("passwords do not match")
		}

		// Generate new salt and key
		newSalt, err := crypto.GenerateSalt()
		if err != nil {
			store.Close()
			return err
		}

		if err := crypto.SaveSalt(sp, newSalt); err != nil {
			store.Close()
			return err
		}

		newKey := crypto.DeriveKey(string(newPw), newSalt)

		// Close the store (encrypts with old key), then re-encrypt with new key
		store.Close()

		encrypted, err := os.ReadFile(dp)
		if err != nil {
			return err
		}
		plaintext, err := crypto.Decrypt(encrypted, oldKey)
		if err != nil {
			return err
		}
		newEncrypted, err := crypto.Encrypt(plaintext, newKey)
		if err != nil {
			return err
		}
		if err := os.WriteFile(dp, newEncrypted, 0o600); err != nil {
			return err
		}

		fmt.Println("Password changed successfully.")
		return nil
	},
}
