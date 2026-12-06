// Command seed-admin creates the first restaurant, branch and owner account.
//
// The password is never taken from flags or environment variables: it is read interactively
// (twice, hidden) or, when stdin is not a terminal, as one line from stdin.
//
//	go run ./cmd/seed-admin -username owner -display-name "Owner"
//	printf '%s\n' "$PASSWORD" | seed-admin -username owner -display-name "Owner"
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"golang.org/x/term"

	"moo-kratha-pos/api/internal/bootstrap"
	"moo-kratha-pos/api/internal/database"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "seed-admin:", err)
		os.Exit(1)
	}
}

func run() error {
	username := flag.String("username", "", "owner username (3-50 chars: a-z 0-9 . _ -)")
	display := flag.String("display-name", "", "owner display name")
	restaurant := flag.String("restaurant", "Moo Kratha", "restaurant name")
	branch := flag.String("branch", "Main Branch", "branch name")
	flag.Parse()

	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is required")
	}
	if *username == "" || *display == "" {
		return errors.New("-username and -display-name are required")
	}
	password, err := readPassword()
	if err != nil {
		return err
	}

	ctx := context.Background()
	db, err := database.Open(ctx, url)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	user, err := bootstrap.CreateOwner(ctx, db.Gorm, bootstrap.Options{
		RestaurantName: *restaurant, BranchName: *branch,
		Username: *username, DisplayName: *display, Password: password,
	})
	if errors.Is(err, bootstrap.ErrOwnerExists) {
		fmt.Println("An owner account already exists; nothing to do.")
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Printf("Created owner %q (id %s).\n", user.Username, user.ID)
	return nil
}

func readPassword() (string, error) {
	fd := int(os.Stdin.Fd()) //nolint:gosec // file descriptors are small integers
	if !term.IsTerminal(fd) {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && line == "" {
			return "", errors.New("no password received on stdin")
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	fmt.Fprint(os.Stderr, "Password: ")
	first, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	fmt.Fprint(os.Stderr, "Repeat password: ")
	second, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	if string(first) != string(second) {
		return "", errors.New("passwords do not match")
	}
	return string(first), nil
}
