ipk-rdt:
	go build -o ipk-rdt .

NixDevShellName:
	@echo go

test:
	go test ./...

clean:
	rm -f ipk-rdt