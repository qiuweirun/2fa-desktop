// Command seed creates a vault with a few accounts in the data directory of
// the current APPDATA. It exists to fill a throwaway vault for manual
// testing of the interface.
package main

import (
	"fmt"
	"log"
	"path/filepath"

	"github.com/qiuweirun/2fa-desktop/internal/core"
)

func main() {
	dir, err := core.DefaultDataDir()
	if err != nil {
		log.Fatal(err)
	}
	path := filepath.Join(dir, "vault.db")

	store, err := core.Open(path)
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()

	const password = "test-master-password"
	if !store.Initialized() {
		if err := store.Initialize(password); err != nil {
			log.Fatal(err)
		}
		fmt.Println("created a new vault")
	}
	if err := store.Unlock(password); err != nil {
		log.Fatal(err)
	}

	accounts := []core.Account{
		{
			Name:    "Aliyun",
			Account: "Controller_qiuweirun@1994040337702899",
			Issuer:  "Aliyun",
			Type:    core.TypeTOTP,
			Secret:  "JBSWY3DPEHPK3PXP",
			Tags:    []string{"work", "aliyun"},
		},
		{
			Name:    "GitHub",
			Account: "qiuweirun",
			Issuer:  "GitHub",
			Type:    core.TypeTOTP,
			Secret:  "KRSXG5CTMVRXEZLUEBSGKZA",
			Tags:    []string{"work"},
		},
	}

	for _, a := range accounts {
		if err := core.ValidateSecret(a.Secret); err != nil {
			log.Fatal(err)
		}
		if _, err := store.Add(a); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("added %s\n", a.Name)
	}
	fmt.Printf("vault at %s, password %q\n", path, password)
}
