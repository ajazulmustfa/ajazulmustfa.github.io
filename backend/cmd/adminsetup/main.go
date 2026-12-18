package main

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"log"
	"os"

	"golang.org/x/crypto/bcrypt"
	"golang.org/x/term"
)

func main() {
	fmt.Print("Enter an admin password (12–72 bytes): ")
	password, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		log.Fatal("Unable to read password from terminal.")
	}
	if len(password) < 12 || len(password) > 72 {
		log.Fatal("Password must contain 12–72 bytes.")
	}

	fmt.Print("Confirm admin password: ")
	confirmation, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil || string(password) != string(confirmation) {
		log.Fatal("Passwords do not match.")
	}

	hash, err := bcrypt.GenerateFromPassword(password, 12)
	if err != nil {
		log.Fatal("Unable to hash password.")
	}

	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		log.Fatal("Unable to create signing secret.")
	}

	fmt.Println("Keep these values private. Set them in your server environment:")
	fmt.Println("ADMIN_PASSWORD_HASH=" + string(hash))
	fmt.Println("JWT_SECRET=" + base64.StdEncoding.EncodeToString(secret))
}
