# Archives d'essai du déballage

- `test.part01.rar`, `test.part02.rar` : RAR en deux volumes, reprises de
  [mholt/archives](https://github.com/mholt/archives/tree/main/testdata) (licence MIT).
- `protege.7z` : 7z chiffré (en-têtes compris), mot de passe `secret` ; contient `dossier/a.txt` et `b.txt`.
- `volumes.7z.001`, `volumes.7z.002` : 7z découpé en volumes de 2 Kio ; contient `gros.txt` et `b.txt`.

Les archives 7z ont été créées avec 7-Zip (`7zz`). Les archives ZIP, y compris la tentative
d'évasion de dossier (« zip slip »), sont fabriquées par les tests eux-mêmes.
