# IPK Project 2 — Reliable File Transfer over UDP (`ipk-rdt`)

Spoľahlivý jednosmerný prenos bajtového streamu cez UDP s vlastným aplikačným
protokolom. Klient streamuje súbor (alebo `stdin`) na server (do súboru alebo
`stdout`) a doručenie je *byte-for-byte* identické aj pri stratových,
preusporiadaných, duplikovaných alebo poškodených paketoch.

- **Autor:** Samuel Vajda (`xvajdas00`)
- **Jazyk implementácie:** Go 1.25
- **Vývojové prostredie:** Nix devShell `go`
---
## Build a spustenie

### Nix dev environment

Projekt sa kompiluje a hodnotí v Nix devShell `go`:

```sh
make NixDevShellName    # vypíše: go
nix develop "git+https://git.fit.vutbr.cz/NESFIT/dev-envs.git#go"
make                    # vyrobí binárku ./ipk-rdt
```

### Mimo devShell (lokálny vývoj)

Stačí Go 1.21+:

```sh
go build -o ipk-rdt .
```

### Make targets

| Cieľ | Akcia |
|---|---|
| `make` / `make ipk-rdt` | Buildne binárku v root adresári |
| `make test` | Spustí všetky Go unit testy (`go test ./...`) |
| `make NixDevShellName` | Vypíše názov požadovaného devShell-u (`go`) |
| `make clean` | Zmaže binárku |

## Rozhranie príkazového riadku

```text
Usage:
  ipk-rdt -s -p PORT [-a ADDRESS] [-o OUTPUT] [-w TIMEOUT] [-h | --help]
  ipk-rdt -c -a HOST -p PORT [-i INPUT] [-w TIMEOUT] [-h | --help]
```

| Flag | Význam |
|---|---|
| `-s` | Server (receiver) — prijíma jeden prenos a skončí |
| `-c` | Klient (sender) — odošle jeden prenos a skončí |
| `-p PORT` | UDP port (1–65535) |
| `-a ADDRESS` | Server: bind adresa (default: všetky rozhrania); klient: cieľový hostname / IPv4 / IPv6 |
| `-i INPUT` | Klient: vstupný súbor; `-` alebo neuvedené = `stdin` |
| `-o OUTPUT` | Server: výstupný súbor; `-` alebo neuvedené = `stdout` |
| `-w TIMEOUT` | Inactivity timeout v sekundách (default 1) |
| `-h`, `--help` | Help, exit 0 |

### Príklady použitia

```sh
# Súbor  súbor
./ipk-rdt -s -p 9000 -o received.bin
./ipk-rdt -c -a 127.0.0.1 -p 9000 -i sample.bin

# stdin -> stdout
./ipk-rdt -s -p 9000
printf 'IPK\n' | ./ipk-rdt -c -a 127.0.0.1 -p 9000

# IPv6
./ipk-rdt -s -p 9000 -a ::1 -o out.bin
./ipk-rdt -c -a ::1 -p 9000 -i in.bin -w 5
```

Ukončenie cez `SIGINT` alebo `SIGTERM` zatvorí soket, sender/receiver vráti
chybu a proces skončí s nenulovým kódom — bez crashu, bez dočasných súborov.

---

## Návrh protokolu

### Formát paketu

Pevná hlavička **20 B**, payload **0–1180 B**, takže celý UDP datagram má
najviac 1200 B (limit zo zadania). Všetky viacbajtové polia sú **big-endian**
(network byte order).

```
 0                   1                   2                   3
 0 1 2 3 4 5 6 7 8 9 0 1 2 3 4 5 6 7 8 9 0 1 2 3 4 5 6 7 8 9 0 1
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
|                          ConnID (32)                          |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
|                            Seq (32)                           |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
|                            Ack (32)                           |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
|     Flags     |        Length         |          Rsv          |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
|                         Checksum (32)                         |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
|                       Payload (0..1180 B)                     |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
```

| Pole | Veľkosť | Popis |
|---|---|---|
| `ConnID` | 4 B | Identifikátor relácie, fixný počas celého prenosu |
| `Seq` | 4 B | Per-segment sekvenčné číslo (DATA/FIN segmenty) |
| `Ack` | 4 B | Kumulatívny ACK: nasledujúci očakávaný `Seq` |
| `Flags` | 1 B | Bitmask: `SYN=0x01`, `ACK=0x02`, `FIN=0x04`, `DATA=0x08` |
| `Length` | 2 B | Dĺžka payloadu (0..1180) |
| `Rsv` | 1 B | Rezervované, pri odosielaní 0, pri prijatí ignorované |
| `Checksum` | 4 B | CRC32 (IEEE) nad celým datagramom s checksum=0 |

### Identifikácia spojenia

Klient pri štarte vygeneruje náhodný nenulový `uint32` cez `crypto/rand`
a pošle ho v SYN. Server ho echo-uje v SYN-ACK. Akýkoľvek paket so zlým
`ConnID` je tichou cestou zahodený. Šanca na kolíziu medzi súbežnými
prenosmi je 1 z 2³².

### Integrita

`Checksum` je CRC32 (`hash/crc32.IEEE`) nad **celým datagramom** (hlavička +
payload), kde pole `Checksum` je počas výpočtu nulové. Pri prijatí receiver
vynuluje pole, prepočíta a porovná. Pri nezhode paket tichou cestou zahodí.
Truncated pakety (kratšie než 20 B) a pakety so `Length`, ktoré nezodpovedá
reálnej dĺžke datagramu, sú tiež zahodené.

### Nadviazanie spojenia (3-way handshake)

```
Klient                              Server
  |  SYN  (ConnID=X)                 |
  |--------------------------------->|
  |  SYN-ACK  (ConnID=X)             |
  |<---------------------------------|
  |  ACK  (ConnID=X)                 |
  |--------------------------------->|
  |          --- session up ---      |
```

Obe strany retransmitujú svoju časť pri vypršaní RTO (100 ms počiatočne,
exponenciálne dvojnásobenie po max 2 s, max 5 retries). Celý handshake je
ohraničený `-w TIMEOUT`.

### Dátový prenos (Selective Repeat s kumulatívnym ACK)

#### Sender

- Sliding window veľkosti **8 segmentov** (konštanta `WindowSize`)
- Pre každú prečítanú porciu vstupu vytvorí DATA paket so sekvenčným číslom
  `next` a uloží ho do `inflight` mapy
- Pri prijatí ACK s `h.Ack > base` posunie `base`, vymaže potvrdené segmenty,
  resetuje RTO a `lastProgress`
- Pri RTO timeoute retransmituje **iba** `inflight[base]` (head)
- Pri 2 duplicate ACK na rovnaké `base` (= receiver buffuje out-of-order
  pakety, hlava chýba) **fast retransmit** posiela `inflight[base]` bez
  čakania na RTO

#### Receiver

- Drží `expected` (nasledujúci očakávaný `Seq`) a buffer `buffered` mapu
  (max 64 záznamov) na out-of-order pakety
- Pri DATA s `Seq == expected`: zapíše do výstupu, posunie `expected`
  a *drainne* všetky súvislé buffrované pakety (`expected+1`, `expected+2`...)
- Pri DATA s `Seq > expected` v rámci buffer-window: **buffuje** (kópiu),
  pošle ACK so súčasným `expected`
- Pri DATA s `Seq < expected`: duplikát, zahodí, ale stále pošle ACK
- Po každom DATA pakete (in-order, OOO, dup) pošle kumulatívny ACK

Tento dizajn (selective repeat s receiver bufferingom + sender fast retransmit)
sa zotavuje rýchlejšie z izolovaných strát a preusporiadaní než klasický
Go-Back-N — jeden RTO retransmit posiela 1 paket, nie celé okno, čo
predchádza paketovým „búrkam" pri vyššom loss rate.

### Ukončenie spojenia (3-way teardown)

```
Klient (sender)                     Server (receiver)
  |  FIN (Seq=N)                     |     N = po poslednej DATA
  |--------------------------------->|
  |  FIN+ACK (Ack=N+1)               |
  |<---------------------------------|
  |  ACK (Ack=N+1)                   |
  |--------------------------------->|
  |          --- session closed ---  |
```

FIN sa správa ako ďalší segment v okne — má svoje `Seq`, môže byť
retransmitovaný cez RTO/fast retransmit, môže byť buffrovaný receiver-om
ak príde out-of-order.

Po odoslaní FIN-ACK receiver zostáva v krátkom **grace periode** (`-w` sekúnd),
počas ktorého akceptuje retransmitovaný FIN a opätovne odpovedá FIN-ACK.
Tým sa pokrýva strata finálneho ACK — TCP-style „TIME_WAIT".

### Konštanty a timeouty

| Konštanta | Hodnota | Význam |
|---|---|---|
| `RTOInitial` | 100 ms | Počiatočný retransmission timeout |
| `RTOMax` | 2000 ms | Strop pri exponenciálnom backoffe |
| `MaxRetries` | 5 | Max RTO opakovaní v handshake fázach |
| `WindowSize` | 8 | Max neacknowledged segmentov v lete |
| `ReceiveBufferSize` | 64 | Max out-of-order paketov v buffer-i |
| `FastRetransmitDupAcks` | 2 | Počet duplicate ACKs pre fast retransmit |

`-w TIMEOUT` (default 1 s) je **inactivity timeout** — bez progresu (ACK
posúvajúci `base`, alebo prijatie nového DATA) za daný čas obe strany skončia
s nenulovým exit kódom. Resetuje sa pri každom validnom *posúvajúcom* pakete.

### Pravidlá pre patologické pakety

| Situácia | Akcia |
|---|---|
| Bad checksum | tichý drop |
| Zlý `ConnID` | tichý drop (defenzia proti zvyškovým paketom) |
| Truncated (< 20 B) | tichý drop |
| `Length` field nezodpovedá veľkosti | tichý drop |
| Rezervované flag bity | akceptuje (forward-compat) |
| Duplicate DATA | drop, znova pošle ACK (kvôli stratenému ACK) |
| Out-of-order DATA | buffer (do limitu), pošle aktuálny ACK |
| Out-of-order FIN | buffer, pošle aktuálny ACK |
| Cudzia IP/port (počas dátovej fázy) | drop |
| Prázdny vstup (0 B) | handshake -> priamy FIN, žiadne DATA |

---

## Testovanie

### Vlastné Go unit testy (`make test`)

Pokrývajú jednotlivé vrstvy izolovane.

```sh
make test
```

| Balík | Súbor | Počet testov | Pokrytie |
|---|---|---|---|
| `internal/protocol` | `packet_test.go` | 7 | Encode/Decode round-trip, oversize, truncated, bad length, corrupt byte, has-flag, header-size |
| `internal/protocol` | `inspect_test.go` | 1 | Učebný — vypisuje paket bajt po bajte (run s `-run Inspect -v`) |
| `internal/transport` | `conn_test.go` | 3 | Loopback handshake, recv timeout, bad-packet rejection |
| `internal/session` | `handshake_test.go` | 4 | Plný handshake, client/server timeout, ignorovanie cudzích SYN-ov |
| `internal/session` | `data_test.go` | 3 | End-to-end transfer (small, 50 KB random, empty input) |

**Celkový výsledok:** 18/18 PASS, ~1 s celkom. Po každej zmene kódu je
`make test` mojou prvou kontrolou.

### Externý test harness (`tests/test_ipk_rdt.c`)

> **Atribúcia:** Test harness `tests/test_ipk_rdt.c` **nie je moja práca**.
> Bol prevzatý zo zdieľaného repozitára spolužiaka
> ([github.com/oguh43/IPK_tests](https://github.com/oguh43/IPK_tests/tree/master/2),
> sprístupnený cez triedny Discord) a používa sa **len na evaluáciu** mojej
> implementácie, nie ako jej súčasť. Neupravoval som ho.

C harness simuluje realistické sieťové problémy cez vlastný UDP proxy
(loss, duplication, reordering, corruption, jitter, delay) a porovnáva
SHA-256 vstupu a výstupu.

Build:
```sh
gcc -D_XOPEN_SOURCE=700 -O2 tests/test_ipk_rdt.c -o test_ipk_rdt -lpthread
```

Spustenie všetkých 21 testov:
```sh
./test_ipk_rdt
```

#### Najnovšie výsledky

```
Results: 18 passed, 3 failed (75.6s)
Failed: jitter, combined, timeout_test
```

| Test | Sieťové podmienky | Výsledok |
|---|---|---|
| normal, normal_large | Čistý kanál (50 / 200 KB) | PASS |
| empty, tiny, binary | Edge cases (0 B, 1 B, všetky bajt hodnoty) | PASS |
| loss_5, loss_15 | 5 % / 15 % packet loss | PASS |
| **loss_30** | 30 % loss (stress test) | **PASS** (8.8 s) |
| reorder | 20 % reorder + 80 ms delay | PASS |
| dup, corrupt | 15 % dup, 10 % korupcia | PASS |
| jitter | ±50 ms jitter + 20 ms delay | FAIL |
| delay | 100 ms RTT každým smerom | PASS |
| combined | 10 % loss + 8 % dup + 10 % reorder + 5 % corrupt + ±30 ms jitter | FAIL |
| timeout_test | 40 % loss + 200 ms delay | FAIL |
| large_1mb, large_5mb | 1 MB / 5 MB pri 3-5 % loss | PASS |
| stdin_stdout | Pipe transfer | PASS |
| ipv6 | IPv6 loopback | PASS |
| signal | SIGTERM počas idle | PASS |
| bad_args | Neplatné argumenty -> nenulový exit | PASS |

#### Analýza zlyhaných testov

Spoločným menovateľom troch zlyhaných testov je **vysoký jitter v kombinácii
s loss/delay**. Náš sender používa **fixný RTO** (100 ms počiatočne,
exponenciálny backoff). Pri jittered linke s RTT okolo 100–140 ms vznikajú
**spurious retransmity** — RTO uplynie skôr než reálne late-arriving ACK.
Bez adaptívneho RTO podľa RFC 6298 (meranie RTT a SRTT/RTTVAR) tento jav
nevieme úplne potlačiť. Viď [Známe obmedzenia](#známe-obmedzenia).

---

## Známe obmedzenia

1. **Fixné RTO bez RTT estimation.** RTO je nastavený staticky
   (100 ms / 2000 ms strop). Pri linkách s RTT > RTO_INITIAL alebo s vysokým
   jitterom vznikajú zbytočné retransmity. Plné riešenie by vyžadovalo RFC
   6298 s SRTT/RTTVAR estimáciou.
2. **Statická veľkosť okna.** `WindowSize = 8` je kompromis. Žiadna
   automatická adaptácia podľa BDP / congestion. Klasická TCP congestion
   control (slow start, AIMD) implementovaná nie je — zadanie ju vyslovene
   nevyžaduje.
3. **Žiadna kompresia.** Stream sa prenáša 1:1.
4. **Žiadna autentifikácia ani šifrovanie.** Zadanie ich vylučuje.
5. **Server obslúži jedno spojenie a skončí.** Paralelný multiplex nie je
   podporovaný — zadanie ho vylučuje.
6. **Bidirectional transfer nepodporovaný.** Vždy len `client -> server`.

---

## Implementačné poznámky a dizajnové rozhodnutia

- **Selective Repeat namiesto Go-Back-N.** Receiver buffuje out-of-order
  pakety (max 64). Sender pri RTO posiela iba head (`base`), pri 2 duplicate
  ACKs robí fast retransmit. Vo vysoko-stratových scenároch sa zotavuje
  rýchlejšie než klasický GBN, lebo neprodukuje paket-stormy.
- **Cumulative ACK.** ACK s `Ack=N` znamená *„prijal som všetko po `Seq=N-1`,
  čakám `N`"*. Receiver využíva `drainBuffer` na monotónny advance.
- **CRC32 IEEE.** Štandardný, rýchly, podporovaný `hash/crc32` v stdlib.
  Detekuje aj jednobajtové korupcie s pravdepodobnosťou prakticky 1.
- **`crypto/rand` pre `ConnID`.** Garantuje uniformnosť a nepredvídateľnosť.
- **`internal/`** balíčky pre layered architecture. `cli`, `protocol`,
  `transport`, `session` — každá vrstva závisí len na nižšej.
- **`os/signal.NotifyContext`** pre clean SIGINT/SIGTERM. Zatvorí soket,
  ktorý odblokuje pending `Recv`, čím sa propaguje chyba hore a `main`
  ukončí proces s exit kódom 1.
- **Kópia payloadu pri `Recv`.** UDP read buffer sa recykluje pre ďalšie
  čítanie, takže payload (sub-slice nad bufferom) by sa pod rukami zmenil.
  Receiver ukladá vlastnú kópiu do buffer mapy.

---

## Referencie

- **RFC 768** — User Datagram Protocol (1980)
- **RFC 9293** — Transmission Control Protocol (revision)
- **RFC 6298** — Computing TCP's Retransmission Timer
- **Kurose, J. F.; Ross, K. W.** *Computer Networking: A Top-Down Approach.*
  Pearson. (kapitoly 3.4, 3.5 — princípy spoľahlivého prenosu, GBN, SR)
- **`tc-netem(8)`** — Linux Traffic Control: Network Emulator manual page
- **NESFIT IPK Project Guidelines** —
  <https://git.fit.vutbr.cz/NESFIT/IPK-Project-Guidelines>
- **Discord**, IPK testy —
  <https://github.com/oguh43/IPK_tests/tree/master/2>
  (externý test harness `tests/test_ipk_rdt.c`, použitý iba na evaluáciu)

Špecifikácia formátu paketu, definícia stavov a ich prechodov sú **vlastné**
(nepreberané z TCP/QUIC/atď.), aj keď sú konceptuálne inšpirované RFC 9293
a poznatkami z prednášok IPK.

## Licencia

Viď `LICENSE` (MIT).
