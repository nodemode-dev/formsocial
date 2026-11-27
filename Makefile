.PHONY: install dev build check clean

install:
	./formsocial_oc_install

dev:
	./formsocial

build:
	./build_app

check:
	go vet ./...
	cd web && npm run typecheck

clean:
	rm -rf bin
