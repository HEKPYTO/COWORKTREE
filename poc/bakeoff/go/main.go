package main

import (
	"crypto/sha1"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

func collect(src string) (dirs []string, files []string, links [][2]string) {
	filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		dst := filepath.Join(os.Args[3], rel)
		if d.Type()&fs.ModeSymlink != 0 {
			tgt, _ := os.Readlink(p)
			links = append(links, [2]string{tgt, dst})
		} else if d.IsDir() {
			dirs = append(dirs, dst)
		} else if d.Type().IsRegular() {
			files = append(files, p+"\x00"+dst)
		}
		return nil
	})
	return
}

func main() {
	mode, src := os.Args[1], os.Args[2]
	t0 := time.Now()
	switch mode {
	case "dirclone":
		if err := unix.Clonefile(src, os.Args[3], 0); err != nil {
			panic(err)
		}
		fmt.Println("ok")
	case "walkclone":
		dirs, files, links := collect(src)
		for _, d := range dirs {
			os.MkdirAll(d, 0o755)
		}
		for _, l := range links {
			os.Symlink(l[0], l[1])
		}
		jobs := make(chan string, 64)
		var wg sync.WaitGroup
		for w := 0; w < 8; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for j := range jobs {
					parts := splitNul(j)
					if err := unix.Clonefile(parts[0], parts[1], unix.CLONE_NOFOLLOW); err != nil {
						panic(err)
					}
				}
			}()
		}
		for _, f := range files {
			jobs <- f
		}
		close(jobs)
		wg.Wait()
		fmt.Println("files", len(files))
	case "hash":
		var files []string
		filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() {
				files = append(files, p)
			}
			return nil
		})
		jobs := make(chan string, 64)
		sums := make(chan int, 64)
		var wg sync.WaitGroup
		for w := 0; w < 8; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for p := range jobs {
					f, _ := os.Open(p)
					st, _ := f.Stat()
					h := sha1.New()
					fmt.Fprintf(h, "blob %d\x00", st.Size())
					io.Copy(h, f)
					f.Close()
					sums <- int(h.Sum(nil)[0])
				}
			}()
		}
		go func() {
			for _, f := range files {
				jobs <- f
			}
			close(jobs)
		}()
		go func() { wg.Wait(); close(sums) }()
		total := 0
		for s := range sums {
			total += s
		}
		fmt.Println("files", len(files), "sum", total)
	}
	fmt.Printf("elapsed_ms=%d\n", time.Since(t0).Milliseconds())
}

func splitNul(s string) [2]string {
	for i := 0; i < len(s); i++ {
		if s[i] == 0 {
			return [2]string{s[:i], s[i+1:]}
		}
	}
	return [2]string{s, ""}
}
