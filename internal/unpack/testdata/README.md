# Unpacking test archives

- `test.part01.rar`, `test.part02.rar`: RAR split into two volumes, taken from
  [mholt/archives](https://github.com/mholt/archives/tree/main/testdata) (MIT licence).
- `protected.7z`: encrypted 7z (headers included), password `secret`; contains `folder/a.txt` and `b.txt`.
- `volumes.7z.001`, `volumes.7z.002`: 7z split into 2 KiB volumes; contains `big.txt` and `b.txt`.

The 7z archives were created with 7-Zip (`7zz`). ZIP archives, including the directory escape attempt
("zip slip"), are built by the tests themselves.
