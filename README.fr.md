<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="design/logo/kit/svg/tandemesh-lockup-horizontal-paper.svg">
    <img src="design/logo/kit/svg/tandemesh-lockup-horizontal-ink.svg" alt="Tandemesh" height="56">
  </picture>
</p>

<p align="center">
  <strong>Faites tourner des agents de code sur vos propres machines, pilotés par les outils que votre équipe utilise déjà.</strong>
</p>

<p align="center">
  <a href="README.md">English</a> ·
  <a href="README.zh-CN.md">简体中文</a> ·
  <a href="README.zh-TW.md">繁體中文</a> ·
  <a href="README.ja.md">日本語</a> ·
  <a href="README.ko.md">한국어</a> ·
  <b>Français</b> ·
  <a href="README.de.md">Deutsch</a>
</p>

<p align="center">
  <a href="https://tandemesh.com/fr/">Site web</a> ·
  <a href="https://tandemesh.com/fr/download/">Télécharger</a>
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue" alt="Licence : Apache-2.0"></a>
  <img src="https://img.shields.io/badge/go-1.27.4%2B-00ADD8" alt="Go 1.27.4+">
  <a href="https://github.com/OpenSlash/tandemesh/releases"><img src="https://img.shields.io/github/v/release/OpenSlash/tandemesh?include_prereleases" alt="Dernière version"></a>
  <a href="https://github.com/OpenSlash/tandemesh/actions/workflows/ci.yml"><img src="https://github.com/OpenSlash/tandemesh/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
</p>

<p align="center">
  <img src="docs/images/tour.webp" alt="Le travail de plusieurs machines arrive dans une seule liste de tâches ; une approbation depuis un téléphone lance un agent." width="900">
</p>

Le film complet, 45 secondes avec le son :

https://github.com/user-attachments/assets/223208d0-f97a-4f33-bea2-920ae33dee5d

> Ce document est une traduction du [README anglais](README.md), qui fait foi en cas de différence. La documentation n’existe pour l’instant qu’en anglais.

---

Tandemesh est un **orchestrateur d’agents de code open source et auto-hébergé**. Il confie les issues de GitHub,
GitLab, Gitea, Jira et Linear à Claude Code, Codex, Gemini CLI et d’autres agents qui tournent sur vos propres machines.
Ils travaillent dans des worktrees Git séparés et demandent votre approbation avant les commandes que vous choisissez.
Les résultats reviennent sous forme de commentaires, et le travail terminé d’un groupe sous forme de pull request en
brouillon. Tandemesh ne fusionne jamais.

Votre outil de suivi reste la source de vérité. Tandemesh garde une projection locale pour la planification et enregistre
comment le travail a été exécuté : exécutions, événements, approbations et artefacts. Il n’y a pas de
cloud Tandemesh : les agents travaillent dans vos dépôts, sur des machines que vous contrôlez, et n’envoient le code
qu’à leur propre fournisseur de modèle et aux services que vous connectez.

## Tourne sur les ordinateurs que vous avez déjà

Connectez n’importe quel ordinateur macOS, Linux ou Windows avec une seule commande, puis envoyez-lui du travail depuis
l’application de bureau, le panneau web ou votre téléphone. Claude Code, Codex et d’autres agents s’y exécutent, avec les
outils et les connexions de cet ordinateur. Voir [Machines](docs/machines.md).

| | |
|---|---|
| **Vos ordinateurs** | macOS, Linux et Windows, un seul ou plusieurs |
| **Agents** | [19 intégrés](docs/machines.md), dont Claude Code, Codex et Gemini CLI, et tout autre agent compatible ACP |
| **Le travail part** | d’une issue, d’un label, d’un commentaire, ou d’un lancement manuel |
| **Suivi** | sur ordinateur, sur le web ou sur téléphone |
| **Résultats** | un commentaire sur l’issue, et une pull request en brouillon pour un groupe |

## Ce que vous pouvez faire

### Voir tout le travail dans une seule liste

Les tickets de GitHub, Jira, Linear, GitLab et d’autres, côte à côte : quel agent s’en charge, sur quelle machine, et
lesquels vous attendent.

<p align="center">
  <img src="docs/images/tasks.webp" alt="Liste de tâches venant de Jira, GitHub, Linear et GitLab, avec leur état, leur machine et leur agent." width="900">
</p>

### Relire ce qu’un agent a terminé

Lisez ce qu’il a fait et ouvrez les modifications. Marquez la tâche comme faite, ou dites quoi changer : le même agent
reprend là où il s’était arrêté.

<p align="center">
  <img src="docs/images/review.webp" alt="Une tâche terminée en attente de relecture, avec le résumé de l’agent, les fichiers modifiés et les propriétés de la tâche." width="900">
</p>

### Travailler directement sur n’importe quelle machine

Ouvrez un terminal ou une conversation sur une machine connectée, avec les fichiers du dossier et ses modifications Git
à côté.

<p align="center">
  <img src="docs/images/direct.webp" alt="Un terminal qui lance des tests sur une machine connectée, avec les fichiers du dossier et un fichier source à côté." width="900">
</p>

### Approuver depuis votre téléphone

Quand un agent veut exécuter une action sensible, il s’arrête et demande. Répondez où que vous soyez.

<p align="center">
  <img src="docs/images/phone-approval.webp" alt="L’application mobile demande d’approuver ou de refuser une commande qu’un agent veut exécuter." width="280">
</p>

## Pourquoi Tandemesh

- **Local d’abord.** Les agents tournent sur votre portable, votre poste de travail ou votre machine de build, avec votre
  chaîne d’outils et vos dépôts. Aucun bac à sable hébergé n’est nécessaire.
- **Apportez votre agent.** Tout agent compatible [ACP](https://agentclientprotocol.com) fonctionne, et 19 sont intégrés, dont
  Claude Code, Codex, Gemini CLI, Cursor Agent, Qwen Code, OpenCode, GitHub Copilot CLI et DeepSeek.
- **Les humains gardent la main.** Les appels d’outils risqués attendent une approbation, chaque exécution est enregistrée,
  et Tandemesh ouvre des pull requests en brouillon. Il ne fusionne jamais.
- **S’intègre à votre façon de travailler.** Déclenchez des exécutions depuis des issues, des commentaires et des webhooks ;
  laissez un groupe d’agents planifier, travailler et relire ensemble ; suivez l’avancement sur ordinateur, sur le web ou
  sur téléphone.
- **Ou parlez directement à un agent.** Ouvrez une conversation ou un terminal sur n’importe laquelle de vos machines,
  depuis votre ordinateur ou votre téléphone.

## Fonctionnement

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/architecture-dark.svg">
    <img src="docs/images/architecture-light.svg" alt="Les issues et commentaires des outils de votre équipe arrivent au plane, auquel se connectent les applications de bureau, web et mobile ; il envoie les exécutions à agentd sur chacune de vos machines, qui lance les agents de code." width="900">
  </picture>
</p>

Le plane planifie et enregistre ; il n’exécute jamais le code des agents. Chaque machine fait tourner agentd, un petit
démon qui gère l’espace de travail, le processus de l’agent, Git et le système de fichiers.

## Fonctionnalités

- **Sources et réécriture :** GitHub, GitLab, Gitea/Forgejo, Gitee, Jira, Linear, Notion, Outline, Slack, Outlook,
  Feishu, Feishu Docs et Plane ; les cartes d’approbation et les rappels partent aussi vers Discord, Telegram,
  Microsoft Teams, DingTalk et WeCom. D’autres plateformes se branchent comme programmes séparés
  ([plugins](docs/plugins.md)). Voir [plateformes](docs/integrations.md).
- **Agents :** backends ACP intégrés, commandes ACP personnalisées, un navigateur du registre ACP et des installations
  gérées (binaire, `npx`, `uvx`).
- **Direct :** discutez avec un agent ou ouvrez un terminal sur n’importe quelle machine connectée, avec les fichiers du
  dossier et ses modifications Git à côté. Divisez et nommez les terminaux, et gardez-en plusieurs ouverts dans des
  onglets ou une liste ([guide](docs/machines.md#direct-conversations)).
- **Groupes :** des agents qui se partagent une tâche : l’un planifie, les membres travaillent, un autre relit et renvoie
  le travail, et une personne confirme là où vous le demandez.
- **Relecture :** le travail terminé vous attend, ses modifications en tête. Marquez-le comme fait, ou renvoyez-le et
  l’agent continue ; si une pull request est ouverte, les nouvelles modifications y sont poussées.
- **Exécutions sans surveillance :** ignorez des éléments selon leur libellé ou un mot-clé avant de lancer un agent, et
  réessayez plus tard une exécution dont le modèle a échoué.
- **Isolation :** un worktree Git par exécution, nettoyé automatiquement.
- **Approbations :** pause sur les appels d’outils sensibles et approbation depuis n’importe quel client.
- **Outils d’IA :** un [point d’accès MCP](docs/mcp.md) permet à Claude Code, Codex et d’autres assistants de configurer
  espaces de travail, agents et automatisations, et de faire avancer les tâches.
- **Accès à distance :** le plane peut rejoindre lui-même votre réseau [Tailscale](https://tailscale.com) ou Headscale,
  tout comme l’application mobile ; aucun des deux n’a besoin de l’application Tailscale ([guide](docs/plane.md)).
- **Clients :**
  - Panneau de contrôle **web**.
  - Application de **bureau** pour Windows et macOS qui fait tout tourner en local, avec icône de barre système et
    démarrage automatique.
  - Application **mobile** pour Android, iOS et HarmonyOS pour suivre les sessions, relire les diffs et approuver en
    déplacement ([guide](docs/mobile.md)).
- **Stockage :** SQLite, dans un seul fichier ; ou PostgreSQL si vous préférez (voir [`.env.example`](.env.example)).

## Démarrage rapide

Il vous faut Go 1.27.4+, Node 20+ avec pnpm, et au moins une CLI d’agent avec un adaptateur ACP (par exemple Claude Code
avec `claude-agent-acp`).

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

Ouvrez <http://127.0.0.1:5173>, créez une tâche et assignez-la à un agent.

Vous préférez une seule application ? Le [client de bureau](apps/desktop/README.md) démarre le plane et le démon pour vous.
Téléchargez-le depuis les [Releases](https://github.com/OpenSlash/tandemesh/releases/latest) : `Tandemesh.dmg` pour macOS
(Apple silicon et Intel) ou `Tandemesh-Setup-amd64.exe` pour Windows. L’application macOS est signée et notariée par Apple.
L’installateur Windows n’est pas encore signé, SmartScreen peut donc afficher un avertissement au premier lancement :
choisissez **Informations complémentaires** → **Exécuter quand même**.

Ensuite, l’application se met à jour toute seule.

## Outils d’IA (MCP)

Le plane sert le [Model Context Protocol](https://modelcontextprotocol.io) sur `/api/v1/mcp`, pour que Claude Code, Codex
ou un autre assistant puisse configurer Tandemesh et faire avancer le travail à votre place, avec exactement vos
permissions. Voir [Outils d’IA (MCP)](docs/mcp.md) pour la configuration.

## Documentation

Les guides se trouvent dans [`docs/`](docs/README.md) (en anglais) : [premiers pas](docs/getting-started.md),
[où tourne le plane](docs/plane.md), [plateformes](docs/integrations.md), [machines](docs/machines.md),
[application mobile](docs/mobile.md), [plugins](docs/plugins.md), [outils d’IA](docs/mcp.md) et
[bonnes pratiques](docs/best-practices.md).

## Configuration

Réglages courants (voir [`.env.example`](.env.example) pour la liste complète) :

| Variable | Défaut | Rôle |
|---|---|---|
| `TANDEMESH_LISTEN` | `127.0.0.1:8080` | adresse d’écoute HTTP |
| `TANDEMESH_DB_PATH` | `tandemesh.db` | fichier SQLite |
| `TANDEMESH_JOIN_TOKEN` | `dev-join-token` (boucle locale uniquement) | jeton utilisé par les machines pour s’enregistrer |
| `TANDEMESH_MASTER_KEY` | vide (boucle locale uniquement) | chiffre les identifiants stockés |
| `TANDEMESH_LOCAL_TOKEN` | vide | exige un jeton bearer pour le navigateur et l’API |
| `TANDEMESH_WORKSPACE` | `on` | un worktree Git par exécution ; avec `off`, les tâches avec un dépôt échouent |
| `TANDEMESH_DATA_DIR` | `~/.tandemesh` | cache des dépôts et espaces de travail des exécutions |

> **Sécurité :** faites tourner le plane sur la boucle locale ou sur un réseau privé de confiance comme Tailscale, jamais
> directement sur Internet. Écouter au-delà de la boucle locale exige `TANDEMESH_JOIN_TOKEN` et `TANDEMESH_MASTER_KEY` ;
> chaque machine reçoit alors son propre jeton à l’enregistrement. Voir [Sécurité](docs/security.md).

## État du projet

Tandemesh 0.1 s’adresse à une personne qui fait tourner des agents sur une ou plusieurs de ses machines. Le déploiement en
équipe n’est pas encore prêt et l’API peut changer avant la 1.0. Voir la [feuille de route](ROADMAP.md).

Par conception, Tandemesh n’inclut **pas** de comptes ni de gestion de sièges, de passerelle de modèles ni de facturation,
ni de fusion automatique.

## Le nom

**Tandemesh = tandem + mesh**, deux mots qui partagent le *m* du milieu.

- **Tandem** : reliés l’un derrière l’autre, et travaillant ensemble. Humains et agents sont réunis sur la même
  tâche : l’un planifie, d’autres exécutent, un autre relit, et un humain décide.
- **Mesh**, « maillage » en anglais : des nœuds reliés entre eux, où le travail est réparti au lieu d’être concentré en un
  seul endroit. Votre portable, votre poste de travail et votre machine de build en sont les nœuds ; les agents tournent
  sur chacun d’eux, au plus près de votre code.

Ensemble : un **réseau collaboratif**, un maillage de machines et d’agents qui travaille comme une seule équipe. Le mesh les
relie ; le tandem les fait travailler ensemble.

## Contribuer

Les contributions sont les bienvenues. Lisez [CONTRIBUTING.md](CONTRIBUTING.md) pour l’installation, les vérifications,
le déroulement des pull requests et les conventions de commit, et [AGENTS.md](AGENTS.md) pour les limites du dépôt.
Utilisez les [formulaires d’issue](https://github.com/OpenSlash/tandemesh/issues/new/choose) pour les bugs et les demandes
de fonctionnalités. En participant, vous acceptez de respecter le [code de conduite](CODE_OF_CONDUCT.md).

## Licence

Tandemesh est distribué sous licence [Apache-2.0](LICENSE). Vous pouvez l’utiliser, le modifier et le distribuer, y
compris à des fins commerciales et en auto-hébergement, à condition de conserver la licence et le fichier
[NOTICE](NOTICE).
