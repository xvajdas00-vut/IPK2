# Changelog

Tento dokument popisuje implementovanú funkcionalitu projektu `ipk-rdt`
a jej známe obmedzenia.

## Implementovaná funkcionalita

### Spoľahlivý prenos cez UDP
- 3-way handshake (`SYN` / `SYN-ACK` / `ACK`) s connection ID
- 3-way teardown (`FIN` / `FIN-ACK` / `ACK`) s `TIME_WAIT`-like grace periodom
- Sliding window sender (8 segmentov) s **Selective Repeat** retransmisiou
- Receiver-side buffering out-of-order paketov (max 64) a in-order delivery
- Cumulative ACK po každom prijatom DATA pakete
- RTO retransmit hlavy okna (head-only) s exponenciálnym backoffom (100 ms → 2000 ms, max 5)
- Fast retransmit po 2 duplicate ACKs
- Inactivity timeout (`-w`) s reštartom pri každom validnom progresnom pakete

### Integrita dát
- CRC32 (IEEE) checksum nad celým datagramom
- Detekcia a tichý drop poškodených, truncated a malformed paketov
- Detekcia a tichý drop paketov z cudzích spojení (mismatch `ConnID`)

### CLI a I/O
- Plné rozhranie podľa zadania: `-c`, `-s`, `-p`, `-a`, `-i`, `-o`, `-w`, `-h`, `--help`
- Vstup zo súboru alebo `stdin` (`-` alebo neuvedené)
- Výstup do súboru alebo `stdout`
- IPv4 aj IPv6 (vrátane hostname rezolúcie)
- Help na `stdout`, chyby na `stderr`, exit kódy 0 (úspech) / 1 (zlyhanie)

### Robustnosť
- Clean shutdown na `SIGINT` a `SIGTERM` (žiadny crash, žiadne dočasné súbory)
- Validácia argumentov s zrozumiteľnými chybovými hláškami
- Empty input (0 B) korektne podporované
- Server akceptuje jeden prenos a skončí

### Testovanie
- 18 vlastných Go unit testov (cez všetky vrstvy: protocol, transport, session)
- Integračné testy pokrývajúce malé/veľké payloady a edge cases
- 18/21 test prešiel v cudzom C-harness teste s UDP impairment proxy

## Známe obmedzenia

1. **Fixné RTO bez RTT estimation (RFC 6298).** Sender používa staticky
   nastavený RTO (100 ms počiatočne, max 2000 ms). Pri linkách s vysokým
   jitterom alebo RTT presahujúcim počiatočný RTO vznikajú zbytočné
   retransmity. Tri externé testy (`jitter`, `combined`, `timeout_test`)
   zlyhávajú práve kvôli tomu — kombinácia high jitter + heavy loss prekročí
   inactivity timeout. Pre full robustness by bolo potrebné implementovať
   adaptívne RTO podľa RFC 6298 (meranie RTT, SRTT/RTTVAR).

2. **Žiadna congestion control.** Veľkosť okna je staticky 8. Žiadny
   slow start, AIMD ani podobný TCP-style algoritmus. Zadanie ho výslovne
   nevyžaduje.

3. **Žiadna kompresia, autentifikácia ani šifrovanie.** Zadanie ich
   nepožaduje.

4. **Server obslúži jeden prenos a skončí.** Paralelný multiplex viacerých
   klientov nie je podporovaný — zadanie ho vylučuje.

5. **Iba jednosmerný transfer.** Vždy `client → server`. Bidirectional
   prenos v rámci jednej session nie je podporovaný — zadanie ho vylučuje.
