# REPO Rewind

Mini-utilitaire Windows pour R.E.P.O. : sauvegarder, restaurer, lancer.

Version 1.6 : actualisation automatique de la liste toutes les 750 ms, même lorsqu’elle est ouverte. Les backups ajoutées ou supprimées manuellement sont prises en compte ; les dossiers importés peuvent avoir un nom libre s’ils contiennent des fichiers `.es3` au premier niveau ou des dossiers de partie `REPO_SAVE_...` avec leur fichier principal. Copiez le contenu du dossier `saves` dans un sous-dossier de `backups` et attendez la fin de la copie avant toute restauration. La sélection est conservée si elle existe ; si elle disparaît, elle est désélectionnée. Aucune nouvelle copie de secours après restauration réussie. Les secours des versions précédentes restent accessibles.

Version 1.5 : sélecteur sombre à deux lignes, liste défilante, boutons Renommer, Supprimer et Ouvrir dossier. La suppression définitive exige une confirmation explicite ; elle ne concerne que la backup sélectionnée et son fichier de nom. Le dossier peut être ouvert même lorsque le jeu tourne.

Version 1.4 : renommage des backups et copies de secours dans le sélecteur. Le nom personnalisé est stocké à côté de la backup dans un fichier `.name` ; les sauvegardes, dates, niveaux et noms des dossiers restent intacts. Laisser le champ vide rétablit le nom automatique.

Version 1.3 : sélection des anciennes backups et copies de secours, niveau enregistré dans les noms des nouvelles backups lorsque lisible, confirmation explicite avant restauration.

Version 1.2 : icône REPO Rewind intégrée à l’exécutable et à la fenêtre.

Version 1.1 : interface native modernisée, thème sombre, icônes, état du jeu et dernière sauvegarde. La logique de stockage reste inchangée. Les boutons et le sélecteur sont accessibles au clavier (Tab, flèches, Entrée ou Espace).

## Utilisation

Téléchargez ou compilez `REPO-Rewind.exe`, puis lancez-le. Steam et le jeu doivent être installés. Aucun PowerShell, aucune installation supplémentaire.

- **Créer une backup** : copie le dossier `%APPDATA%\..\LocalLow\semiwork\Repo\saves` vers un dossier horodaté. Chaque fichier copié est vérifié par SHA-256.
- **Sélectionner une backup** : la liste présente les backups et les copies de secours, triées par date, avec leur niveau enregistré (ou « Niveau inconnu »).
- **Supprimer** : efface définitivement uniquement la backup ou copie de secours sélectionnée, après confirmation.
- **Ouvrir dossier** : ouvre le dossier `backups` dans l’Explorateur Windows (les secours sont dans le dossier voisin `recovery`).
- **Renommer** : attribue un nom personnalisé à la backup sélectionnée sans modifier son contenu.
- **Restaurer la backup sélectionnée** : après confirmation, prépare une copie vérifiée, remplace uniquement `saves`, puis supprime les anciennes sauvegardes actives. La backup sélectionnée reste intacte, mais aucune nouvelle copie de secours n’est créée. Le dossier actif précédent est déplacé temporairement dans `staging` pendant le remplacement ; en cas d’échec, il est remis en place si possible, sinon son emplacement est indiqué. Un arrêt brutal peut laisser ce dossier temporaire dans `staging/restore-*/previous-saves`.
- **Lancer R.E.P.O.** : ouvre `steam://rungameid/3241660`.

Les actions de modification et de lancement sont bloquées si `REPO.exe` est détecté. L'utilitaire vérifie aussi le processus avant de publier une backup ou remplacer une sauvegarde et bloque les lancements simultanés depuis l'outil. Ne lancez pas le jeu depuis Steam pendant une opération. Les backups et anciennes copies de secours sont stockées localement dans `%APPDATA%\..\LocalLow\RepoRewind\backups` et `recovery`. Elles ne sont jamais envoyées sur GitHub. Les anciennes backups ne sont pas supprimées automatiquement. Les dossiers existants restent compatibles et ne sont pas renommés ; le niveau est lu pour leur affichage. Les nouveaux dossiers utilisent le suffixe `-niveau-12` (ou plusieurs niveaux, par exemple `-niveau-2_12`). Si la lecture échoue, le niveau est indiqué comme inconnu ; cela ne bloque jamais la sauvegarde. Le niveau est la valeur brute de `runStats.level` dans chaque fichier principal, et peut différer du niveau affiché en jeu. La lecture ES3 utilise les informations de format publiées dans [REPO Save Editor](https://github.com/N0edL/R.E.P.O-Save-Editor) et [repo-save-manager](https://docs.rs/repo-save-manager/latest/repo_save_manager/save_bundle/struct.SaveBundle.html), sans dépendance externe ni modification des données. En cas de conflit, Steam Cloud peut écraser des données locales : vérifiez ses réglages et ses propositions de synchronisation.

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
