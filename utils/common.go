package utils

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/ktr0731/go-fuzzyfinder"
	"github.com/niemeyer/pretty"
)

// isInteger checks if a string represents a valid integer
func IsInteger(s string) bool {
	_, err := strconv.Atoi(s)
	return err == nil
}

func WaitForUserInput() {
	fmt.Println("Press Enter to continue...")
	reader := bufio.NewReader(os.Stdin)
	_, _ = reader.ReadString('\n')
}

func PrintAndWait(message string) {
	fmt.Println(message)
	WaitForUserInput()
}

// ClearScreen clears the terminal screen (cross-platform)
func ClearScreen() {
	// ANSI escape codes work on modern terminals (Windows 10+, Unix/Linux/Mac)
	fmt.Print("\033[2J\033[H")
}

func GetUserInput(scanner *bufio.Scanner) string {
	fmt.Print("> ")
	if !scanner.Scan() {
		return ""
	}
	line := strings.TrimSpace(scanner.Text())
	return line
}

// PrintObj prints an object structure with all keys and values using JSON formatting.
// Falls back to pretty print if JSON marshaling fails.
func PrintObj(obj interface{}, label string) {
	if label != "" {
		fmt.Printf("%s:\n", label)
	}
	jsonData, jsonErr := json.MarshalIndent(obj, "", "  ")
	if jsonErr == nil {
		fmt.Println(string(jsonData))
	} else {
		// Fallback to pretty print if JSON fails
		pretty.Printf("%+v\n", obj)
	}
}

func PrettyPrint(data any) {
	// data can be a struct, slice, or map
	b, err := json.MarshalIndent(data, "", "    ")
	if err == nil {
		fmt.Println(string(b))
	}
}

// OpenFile opens a file using the system's default application.
// On Windows: uses PowerShell to open the file
// On Linux: uses xdg-open
// On Mac OS: uses open
func OpenFile(filePath string) error {
	var cmd *exec.Cmd

	switch runtime.GOOS {
	case "windows":
		// Use PowerShell to open the file (Invoke-Item handles the file path)
		cmd = exec.Command("powershell", "-Command", fmt.Sprintf("Invoke-Item '%s'", filePath))
	case "linux":
		// Use xdg-open for Linux
		cmd = exec.Command("xdg-open", filePath)
	case "darwin":
		// Use open for Mac OS
		cmd = exec.Command("open", filePath)
	default:
		return fmt.Errorf("unsupported operating system: %s", runtime.GOOS)
	}

	return cmd.Run()
}

// OpenDirectory opens a folder in the default file manager (Explorer / Finder / xdg-open).
func OpenDirectory(dirPath string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer", dirPath)
	case "darwin":
		cmd = exec.Command("open", dirPath)
	case "linux":
		cmd = exec.Command("xdg-open", dirPath)
	default:
		return fmt.Errorf("unsupported operating system: %s", runtime.GOOS)
	}
	return cmd.Run()
}

// CopyToClipboard copies text to the system clipboard.
func CopyToClipboard(text string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("pbcopy")
	case "linux":
		switch {
		case commandExists("wl-copy"):
			cmd = exec.Command("wl-copy")
		case commandExists("xclip"):
			cmd = exec.Command("xclip", "-selection", "clipboard")
		case commandExists("xsel"):
			cmd = exec.Command("xsel", "--clipboard", "--input")
		default:
			return fmt.Errorf("no clipboard utility found (install wl-copy, xclip, or xsel)")
		}
	case "windows":
		cmd = exec.Command("clip")
	default:
		return fmt.Errorf("unsupported operating system: %s", runtime.GOOS)
	}

	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

func commandExists(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// OpenITermInDirectory opens iTerm on macOS and cds into dirPath.
// If iTerm is already running, a new tab is created in the current window.
func OpenITermInDirectory(dirPath string) error {
	if runtime.GOOS != "darwin" {
		return fmt.Errorf("odir is only supported on macOS")
	}

	if dirPath == "" {
		return fmt.Errorf("empty directory path")
	}
	absPath, err := filepath.Abs(dirPath)
	if err != nil {
		return err
	}

	const script = `
on run argv
	set dirPath to item 1 of argv
	set cdCommand to "cd " & quoted form of dirPath

	if application "iTerm" is running then
		tell application "iTerm"
			activate
			if (count of windows) is 0 then
				create window with default profile
			else
				tell current window
					create tab with default profile
				end tell
			end if
			delay 0.2
			tell current session of current window
				write text cdCommand
			end tell
		end tell
	else
		tell application "iTerm"
			activate
			delay 0.4
			if (count of windows) is 0 then
				create window with default profile
			end if
			delay 0.2
			tell current session of current window
				write text cdCommand
			end tell
		end tell
	end if
end run
`

	cmd := exec.Command("osascript", "-e", script, absPath)
	output, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(output))
		if msg == "" {
			return err
		}
		return fmt.Errorf("%w: %s", err, msg)
	}
	return nil
}

// OpenDirectoryInCursor opens dirPath in Cursor.
func OpenDirectoryInCursor(dirPath string) error {
	return openDirectoryInEditor(dirPath, "cursor", "Cursor")
}

// OpenDirectoryInVSCode opens dirPath in Visual Studio Code.
func OpenDirectoryInVSCode(dirPath string) error {
	return openDirectoryInEditor(dirPath, "code", "Visual Studio Code")
}

func openDirectoryInEditor(dirPath, cliName, macAppName string) error {
	if dirPath == "" {
		return fmt.Errorf("empty directory path")
	}
	absPath, err := filepath.Abs(dirPath)
	if err != nil {
		return err
	}

	if commandExists(cliName) {
		return exec.Command(cliName, absPath).Run()
	}

	if runtime.GOOS == "darwin" {
		return exec.Command("open", "-a", macAppName, absPath).Run()
	}

	return fmt.Errorf("%s CLI not found in PATH", cliName)
}

func SelectItemFromList(list []string) (*string, error) {
	if len(list) == 0 {
		return nil, errors.New("empty list")
	}
	items := list

	// Find: itemFunc maps index to display string. WithAlignTop pins the UI to the top of the terminal
	// (upstream go-fuzzyfinder anchors to the bottom by default).
	idx, err := fuzzyfinder.Find(items, func(i int) string {
		return items[i]
	}, fuzzyfinder.WithAlignTop())

	if err != nil {
		if err == fuzzyfinder.ErrAbort {
			fmt.Println("Выбор отменен")
			return nil, errors.New("selection aborted")
		}
		return nil, err
	}

	// 3. Получение результата по выбранному индексу
	fmt.Printf("Вы выбрали: %s\n", items[idx])
	return &items[idx], nil
}

func SelectIndexesFromList(list []string) ([]int, error) {
	if len(list) == 0 {
		return []int{}, nil
	}
	items := list

	// Find: itemFunc maps index to display string. WithAlignTop pins the UI to the top of the terminal
	// (upstream go-fuzzyfinder anchors to the bottom by default).
	indexes, err := fuzzyfinder.FindMulti(items, func(i int) string {
		return items[i]
	}, fuzzyfinder.WithAlignTop())

	if err != nil {
		if err == fuzzyfinder.ErrAbort {
			fmt.Println("Выбор отменен")
			return nil, errors.New("selection aborted")
		}
		return nil, err
	}

	return indexes, nil
}
