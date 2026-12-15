package main

import (
	"bufio"
	"encoding/hex"
	"errors"
	"io"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/config"
	"github.com/nodemode-dev/formsocial/internal/formsecrets"
)

const appID = "formsocial"

func openKeys(cfg config.Config, stdin io.Reader) (*formsecrets.Store, error) {
	if !cfg.KeyPipe {
		return formsecrets.New(appID, cfg.DataDir, nil, "")
	}
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && line == "" {
		return nil, errors.New("the app gave no key on standard input")
	}
	key, err := hex.DecodeString(strings.TrimSpace(line))
	if err != nil || len(key) != 32 {
		return nil, errors.New("the key on standard input is not a 32-byte key")
	}
	defer clear(key)
	return formsecrets.New(appID, cfg.DataDir, key, "")
}
