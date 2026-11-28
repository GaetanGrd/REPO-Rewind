# REPO Rewind

Mini-utilitaire Windows pour R.E.P.O. : sauvegarder, restaurer, lancer.

Version 1.2 : icône REPO Rewind intégrée à l’exécutable et à la fenêtre.

Version 1.1 : interface native modernisée, thème sombre, icônes, état du jeu et dernière sauvegarde. La logique de stockage reste inchangée. Les trois boutons sont accessibles au clavier (Tab, Entrée ou Espace).

## Utilisation

Téléchargez ou compilez `REPO-Rewind.exe`, puis lancez-le. Steam et le jeu doivent être installés. Aucun PowerShell, aucune installation supplémentaire.

- **Créer une backup** : copie le dossier `%APPDATA%\..\LocalLow\semiwork\Repo\saves` vers un dossier horodaté. Chaque fichier copié est vérifié par SHA-256.
- **Restaurer la dernière backup** : après confirmation, prépare une copie vérifiée puis déplace l'ancienne sauvegarde dans `recovery`, avant de remplacer uniquement `saves`.
- **Lancer R.E.P.O.** : ouvre `steam://rungameid/3241660`.

Les actions sont bloquées si `REPO.exe` est détecté. L'utilitaire vérifie aussi le processus avant de publier une backup ou remplacer une sauvegarde et bloque les lancements simultanés depuis l'outil. Ne lancez pas le jeu depuis Steam pendant une opération. Les backups et anciennes sauvegardes sont stockées localement dans `%APPDATA%\..\LocalLow\RepoRewind\backups` et `recovery`. Elles ne sont jamais envoyées sur GitHub. Les anciennes backups ne sont pas supprimées automatiquement. En cas de conflit, Steam Cloud peut écraser des données locales : vérifiez ses réglages et ses propositions de synchronisation.

## Compilation

Go 1.23 ou ultérieur, aucun module externe. Depuis PowerShell :

```powershell
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
go build -trimpath -ldflags '-s -w -H=windowsgui' -o REPO-Rewind.exe .
```

L’icône multirésolution `assets/rewind.ico` et sa ressource `icon_windows_amd64.syso` sont incluses. Si l’icône est modifiée, régénérez la ressource avec `python tools/build_icon.py` avant de compiler.

Tests du stockage : `go test ./...` (sur Linux, ou Windows avec Go installé). L'interface Windows et le lancement Steam nécessitent une validation sur un PC Windows. L'exécutable n'est pas signé.
