ipk-rdt:
	go build -o ipk-rdt .

NixDevShellName:
	@echo go

test:
	go test ./... -v

clean:
	rm -f ipk-rdt