package cursor

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func AccessToken() (string, error) {
	if token := os.Getenv("CURSOR_ACCESS_TOKEN"); token != "" {
		return token, nil
	}
	return readFromDB()
}

func readFromDB() (string, error) {
	dbPath, err := dbFilePath()
	if err != nil {
		return "", err
	}

	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		return "", fmt.Errorf("cursor database not found at %s; is Cursor installed?", dbPath)
	}

	out, err := exec.Command("sqlite3", dbPath,
		"SELECT value FROM ItemTable WHERE key='cursorAuth/accessToken' LIMIT 1",
	).Output()
	if err != nil {
		return "", fmt.Errorf(
			"could not read cursor token (sqlite3 required): %w\n"+
				"  set CURSOR_ACCESS_TOKEN env var as an alternative", err)
	}

	token := strings.TrimSpace(string(out))
	if token == "" {
		return "", fmt.Errorf("cursor access token not found; open Cursor and sign in first")
	}
	return token, nil
}

func dbFilePath() (string, error) {
	var base string
	switch runtime.GOOS {
	case "darwin":
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, "Library", "Application Support", "Cursor")
	case "linux":
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".config", "Cursor")
	case "windows":
		base = filepath.Join(os.Getenv("APPDATA"), "Cursor")
	default:
		return "", fmt.Errorf("unsupported OS: %s", runtime.GOOS)
	}
	return filepath.Join(base, "User", "globalStorage", "state.vscdb"), nil
}

func DefaultBaseURL() string {
	return "https://api2.cursor.sh"
}

var Models = []string{
	"claude-3-5-sonnet-20241022",
	"claude-3-5-haiku-20241022",
	"claude-3-opus-20240229",
	"gpt-4o",
	"gpt-4o-mini",
	"o1",
	"o3-mini",
	"cursor-small",
	"gemini-2.0-flash",
}
