// The pretend Jentera as a program, for a test of the installed app: it opens a terminal
// on every computer that connects, and types what its arguments say.
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/alphanusa/public_jentera_desktop/internal/fake"
)

func main() {
	j := fake.Start()
	j.Do(func() {
		j.Opened = func(t *fake.Terminal) {
			for _, line := range os.Args[1:] {
				// The shell shows its prompt first.
				time.Sleep(3 * time.Second)
				if err := t.Type(line); err != nil {
					fmt.Println("gagal mengetik:", err)
				}
			}
			for seen := 0; ; time.Sleep(time.Second) {
				if text := t.Text(); len(text) > seen {
					fmt.Printf("terminal %q\n", text[seen:])
					seen = len(text)
				}
			}
		}
	})
	fmt.Println("alamat", j.URL)
	select {}
}
