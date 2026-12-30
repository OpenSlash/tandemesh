<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="design/logo/kit/svg/tandemesh-lockup-horizontal-paper.svg">
    <img src="design/logo/kit/svg/tandemesh-lockup-horizontal-ink.svg" alt="Tandemesh" height="56">
  </picture>
</p>

<p align="center">
  <strong>Coding-Agents auf deinen eigenen Maschinen, gesteuert über die Tools, die dein Team schon nutzt.</strong>
</p>

<p align="center">
  <a href="README.md">English</a> ·
  <a href="README.zh-CN.md">简体中文</a> ·
  <a href="README.zh-TW.md">繁體中文</a> ·
  <a href="README.ja.md">日本語</a> ·
  <a href="README.ko.md">한국어</a> ·
  <a href="README.fr.md">Français</a> ·
  <b>Deutsch</b>
</p>

<p align="center">
  <a href="https://tandemesh.com/de/">Website</a> ·
  <a href="https://tandemesh.com/de/download/">Download</a>
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue" alt="Lizenz: Apache-2.0"></a>
  <img src="https://img.shields.io/badge/go-1.27.4%2B-00ADD8" alt="Go 1.27.4+">
  <a href="https://github.com/OpenSlash/tandemesh/releases"><img src="https://img.shields.io/github/v/release/OpenSlash/tandemesh?include_prereleases" alt="Neueste Version"></a>
  <a href="https://github.com/OpenSlash/tandemesh/actions/workflows/ci.yml"><img src="https://github.com/OpenSlash/tandemesh/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
</p>

<p align="center">
  <img src="docs/images/tour.webp" alt="Arbeit von mehreren Maschinen landet in einer Aufgabenliste; eine Freigabe vom Handy setzt einen Agent in Gang." width="900">
</p>

Der ganze Film, 45 Sekunden mit Ton:

https://github.com/user-attachments/assets/223208d0-f97a-4f33-bea2-920ae33dee5d

> Dies ist eine Übersetzung des [englischen README](README.md); bei Abweichungen gilt die englische Fassung. Die Dokumentation gibt es bisher nur auf Englisch.

---

Tandemesh ist ein **quelloffener, selbst gehosteter Orchestrator für Coding-Agents**. Es übergibt Issues aus GitHub,
GitLab, Gitea, Jira und Linear an Claude Code, Codex, Gemini CLI und andere Agents auf deinen eigenen Maschinen. Sie
arbeiten in getrennten Git-Worktrees und bitten vor den Befehlen, die du festlegst, um deine Freigabe. Ergebnisse kommen
als Kommentare zurück, die fertige Arbeit einer Gruppe als Draft-PR. Tandemesh führt nie selbst zusammen.

Dein Issue-Tracker bleibt die maßgebliche Quelle. Tandemesh hält eine lokale Projektion für die Planung und zeichnet auf,
wie Arbeit ausgeführt wurde: Ausführungen, Ereignisse, Freigaben und Artefakte. Es gibt keine
Tandemesh-Cloud: Agents arbeiten in deinen Repositorys, auf Maschinen, die du kontrollierst, und senden Code nur an
ihren eigenen Modellanbieter und an die Dienste, die du verbindest.

## Läuft auf den Computern, die du schon hast

Verbinde jeden macOS-, Linux- oder Windows-Computer mit einem Befehl und schick ihm Arbeit aus der Desktop-App, dem
Web-Panel oder vom Handy. Claude Code, Codex und andere Agents laufen dort, mit den Werkzeugen und Anmeldungen dieses
Computers. Siehe [Maschinen](docs/machines.md).

| | |
|---|---|
| **Deine Computer** | macOS, Linux und Windows, einer oder mehrere |
| **Agents** | [25 eingebaut](docs/machines.md), darunter Claude Code, Codex und Gemini CLI, dazu jeder andere, der ACP spricht |
| **Arbeit beginnt mit** | einem Issue, einem Label, einem Kommentar oder von Hand |
| **Verfolgen** | am Desktop, im Web oder auf dem Handy |
| **Ergebnisse** | ein Kommentar am Issue und von einer Gruppe ein Draft-PR |

## Was du damit machen kannst

### Alle Arbeit in einer Liste sehen

Issues aus GitHub, Jira, Linear, GitLab und anderen nebeneinander: welcher Agent sie hat, auf welcher Maschine, und
welche auf dich warten.

<p align="center">
  <img src="docs/images/tasks.webp" alt="Aufgabenliste mit Issues aus Jira, GitHub, Linear und GitLab, jeweils mit Status, Maschine und Agent." width="900">
</p>

### Prüfen, was ein Agent fertiggestellt hat

Lies, was er getan hat, und öffne die Änderungen. Markiere die Aufgabe als erledigt oder schreib, was sich ändern soll,
dann macht derselbe Agent dort weiter, wo er aufgehört hat.

<p align="center">
  <img src="docs/images/review.webp" alt="Eine fertige Aufgabe, die auf Prüfung wartet, mit Zusammenfassung des Agents, geänderten Dateien und Eigenschaften." width="900">
</p>

### Direkt auf jeder Maschine arbeiten

Öffne ein Terminal oder eine Unterhaltung auf einer verbundenen Maschine, mit den Dateien und Git-Änderungen des Ordners
daneben.

<p align="center">
  <img src="docs/images/direct.webp" alt="Ein Terminal auf einer verbundenen Maschine führt Tests aus, daneben die Dateien des Ordners und eine Quelldatei." width="900">
</p>

### Vom Handy aus freigeben

Will ein Agent etwas Heikles ausführen, hält er an und fragt. Antworte, wo immer du bist.

<p align="center">
  <img src="docs/images/phone-approval.webp" alt="Die mobile App fragt, ob ein Befehl eines Agents freigegeben oder abgelehnt werden soll." width="280">
</p>

## Warum Tandemesh

- **Local-first.** Agents laufen auf deinem Laptop, deiner Workstation oder deiner Build-Maschine, mit deiner Toolchain
  und deinen Repositorys. Keine gehostete Sandbox nötig.
- **Bring deinen eigenen Agent mit.** Jeder [ACP](https://agentclientprotocol.com)-kompatible Agent funktioniert;
  25 sind eingebaut, darunter Claude Code, Codex, Gemini CLI, Cursor Agent, Qwen Code, OpenCode, GitHub Copilot CLI
  und DeepSeek.
- **Menschen behalten die Kontrolle.** Riskante Tool-Aufrufe warten auf Freigabe, jede Ausführung wird aufgezeichnet, und
  Tandemesh öffnet Draft-PRs. Es merged nie.
- **Passt in deinen Workflow.** Starte Ausführungen aus Issues, Kommentaren und Webhooks; lass eine Gruppe von Agents
  gemeinsam planen, arbeiten und prüfen; verfolge den Fortschritt auf Desktop, im Web oder auf dem Handy.
- **Oder sprich direkt mit einem Agent.** Öffne eine Unterhaltung oder ein Terminal auf jeder deiner Maschinen, am
  Rechner oder auf dem Handy.

## So funktioniert es

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/architecture-dark.svg">
    <img src="docs/images/architecture-light.svg" alt="Issues und Kommentare aus den Tools deines Teams erreichen die Plane, mit der sich Desktop, Web und Mobile verbinden; sie schickt Ausführungen an agentd auf jeder deiner Maschinen, das die Coding-Agents startet." width="900">
  </picture>
</p>

Die Plane plant und zeichnet auf; sie führt nie Agent-Code aus. Auf jeder Maschine läuft agentd, ein kleiner Daemon, der
Workspace, Agent-Prozess, Git und Dateisystem verwaltet.

## Funktionen

- **Quellen und Rückschreiben:** GitHub, GitLab, Gitea/Forgejo, Gitee, Jira, Linear, Notion, Outline, Slack, Outlook,
  Feishu, Feishu Docs und Plane; Freigabekarten und Erinnerungen gehen außerdem an Discord, Telegram, Microsoft Teams,
  DingTalk und WeCom. Weitere Plattformen werden als eigene Programme angebunden ([Plugins](docs/plugins.md)).
  Siehe [Plattformen](docs/integrations.md).
- **Agents:** eingebaute ACP-Backends, eigene ACP-Befehle, ein Browser für die ACP Registry und verwaltete Installation
  (Binary, `npx`, `uvx`).
- **Direkt:** chatte mit einem Agent oder öffne ein Terminal auf jeder verbundenen Maschine, mit den Dateien und
  Git-Änderungen des Ordners daneben. Teile und benenne Terminals und halte mehrere in Tabs oder einer Liste offen
  ([Anleitung](docs/machines.md#direct-conversations)).
- **Gruppen:** Agents, die sich eine Aufgabe teilen: einer plant, Mitglieder arbeiten, ein anderer prüft und schickt Arbeit
  zurück, und ein Mensch bestätigt, wo du es verlangst.
- **Prüfung:** fertige Arbeit wartet auf dich, mit den Änderungen obenan. Markiere sie als erledigt oder schicke sie
  zurück, dann macht der Agent weiter; ist ein Pull Request offen, werden die neuen Änderungen dorthin gepusht.
- **Unbeaufsichtigte Ausführungen:** überspringe Einträge nach Label oder Stichwort, bevor ein Agent startet, und
  versuche eine Ausführung später erneut, wenn ihr Modell ausfällt.
- **Isolation:** ein Git-worktree pro Ausführung, automatisch aufgeräumt.
- **Freigaben:** Pause bei heiklen Tool-Aufrufen, Freigabe von jedem Client aus.
- **KI-Tools:** ein [MCP-Endpunkt](docs/mcp.md) lässt Claude Code, Codex und andere Assistenten Workspaces, Agents und
  Automatisierungen einrichten und Aufgaben voranbringen.
- **Fernzugriff:** die Plane kann deinem [Tailscale](https://tailscale.com)- oder Headscale-Netz selbst beitreten, die
  mobile App ebenso; beide brauchen die Tailscale-App nicht ([Anleitung](docs/plane.md)).
- **Clients:**
  - **Web**-Kontrollfeld.
  - **Desktop**-App für Windows und macOS, die alles lokal ausführt, mit Tray-Symbol und Autostart.
  - **Mobile** App für Android, iOS und HarmonyOS, um unterwegs Sitzungen zu verfolgen, Diffs zu prüfen und freizugeben
    ([Anleitung](docs/mobile.md)).
- **Speicher:** SQLite, in einer Datei; auf Wunsch PostgreSQL (siehe [`.env.example`](.env.example)).

## Schnellstart

Du brauchst Go 1.27.4+, Node 20+ mit pnpm und mindestens eine Agent-CLI mit ACP-Adapter (zum Beispiel Claude Code mit
`claude-agent-acp`).

```bash
git clone https://github.com/OpenSlash/tandemesh.git
cd tandemesh

# 1. control plane on :8080
go run ./cmd/tandemesh-plane

# 2. second terminal: register this machine as an execution host
go run ./cmd/tandemesh-agentd -name dev-1 -runner acp -workdir ~/tandemesh-work

# 3. third terminal: web UI
cd web && pnpm install && pnpm dev
```

Öffne <http://127.0.0.1:5173>, lege eine Aufgabe an und weise sie einem Agent zu.

Lieber eine einzige App? Der [Desktop-Client](apps/desktop/README.md) startet Plane und Daemon für dich. Lade ihn unter
[Releases](https://github.com/OpenSlash/tandemesh/releases/latest) herunter: `Tandemesh.dmg` für macOS (Apple Silicon und
Intel) oder `Tandemesh-Setup-amd64.exe` für Windows. Die macOS-App ist von Apple signiert und notarisiert. Der
Windows-Installer ist noch nicht codesigniert, daher kann SmartScreen beim ersten Start warnen: wähle **Weitere
Informationen** → **Trotzdem ausführen**.

Danach aktualisiert sich die App selbst.

## KI-Tools (MCP)

Die Plane stellt das [Model Context Protocol](https://modelcontextprotocol.io) unter `/api/v1/mcp` bereit, damit Claude
Code, Codex oder ein anderer Assistent Tandemesh für dich einrichten und Arbeit voranbringen kann, mit genau deinen
Berechtigungen. Die Einrichtung steht unter [KI-Tools (MCP)](docs/mcp.md).

## Dokumentation

Die Anleitungen liegen in [`docs/`](docs/README.md) (auf Englisch): [Erste Schritte](docs/getting-started.md),
[wo die Plane läuft](docs/plane.md), [Plattformen](docs/integrations.md), [Maschinen](docs/machines.md),
[Mobile App](docs/mobile.md), [Plugins](docs/plugins.md), [KI-Tools](docs/mcp.md) und
[Best Practices](docs/best-practices.md).

## Konfiguration

Häufige Einstellungen (alle stehen in [`.env.example`](.env.example)):

| Variable | Standard | Zweck |
|---|---|---|
| `TANDEMESH_LISTEN` | `127.0.0.1:8080` | HTTP-Adresse |
| `TANDEMESH_DB_PATH` | `tandemesh.db` | SQLite-Datei |
| `TANDEMESH_JOIN_TOKEN` | `dev-join-token` (nur Loopback) | Token, mit dem sich Maschinen registrieren |
| `TANDEMESH_MASTER_KEY` | leer (nur Loopback) | verschlüsselt gespeicherte Zugangsdaten |
| `TANDEMESH_LOCAL_TOKEN` | leer | verlangt ein Bearer-Token für Browser- und API-Zugriffe |
| `TANDEMESH_WORKSPACE` | `on` | ein Git-worktree pro Ausführung; mit `off` schlagen Aufgaben mit Repository fehl |
| `TANDEMESH_DATA_DIR` | `~/.tandemesh` | Repository-Cache und Workspaces der Ausführungen |

> **Sicherheit:** Betreibe die Plane auf Loopback oder in einem vertrauenswürdigen privaten Netz wie Tailscale, nie direkt
> im Internet. Wer über Loopback hinaus lauscht, braucht `TANDEMESH_JOIN_TOKEN` und `TANDEMESH_MASTER_KEY`; jede Maschine
> bekommt dann bei der Registrierung ihr eigenes Token. Siehe [Sicherheit](docs/security.md).

## Status

Tandemesh 0.1 ist für eine Person gedacht, die Agents auf einer oder mehreren eigenen Maschinen laufen lässt. Der Einsatz
im Team ist noch nicht so weit, und die API kann sich vor 1.0 ändern. Siehe die [Roadmap](ROADMAP.md).

Bewusst enthält Tandemesh **keine** Konten oder Sitzplatzverwaltung, kein Modell-Gateway oder Abrechnung und kein
automatisches Mergen.

## Der Name

**Tandemesh = Tandem + Mesh**, zwei Wörter, die sich das *m* in der Mitte teilen.

- **Tandem**: hintereinander verbunden und gemeinsam am Werk. Menschen und Agents arbeiten an derselben
  Aufgabe: einer plant, andere arbeiten, ein weiterer prüft, und ein Mensch entscheidet.
- **Mesh**: ein Netz verbundener Knoten, in dem sich die Arbeit verteilt, statt an einem Ort zu liegen. Dein Laptop, deine
  Workstation und deine Build-Maschine sind die Knoten; Agents laufen auf jedem davon, direkt neben deinem Code.

Zusammen: ein **Netzwerk für Zusammenarbeit**, ein Mesh aus Maschinen und Agents, das als ein Team arbeitet. Das Mesh
verbindet sie; das Tandem lässt sie zusammenarbeiten.

## Mitmachen

Beiträge sind willkommen. Lies [CONTRIBUTING.md](CONTRIBUTING.md) zu Einrichtung, Prüfungen, Pull-Request-Ablauf und
Commit-Konventionen und [AGENTS.md](AGENTS.md) zu den Grenzen des Repositorys. Nutze die
[Issue-Formulare](https://github.com/OpenSlash/tandemesh/issues/new/choose) für Bugs und Feature-Wünsche. Mit deiner
Teilnahme stimmst du dem [Verhaltenskodex](CODE_OF_CONDUCT.md) zu.

## Lizenz

Tandemesh steht unter der [Apache-2.0](LICENSE)-Lizenz. Du darfst es nutzen, verändern und weitergeben, auch kommerziell
und selbst gehostet, solange du die Lizenz und die [NOTICE](NOTICE) beibehältst.
