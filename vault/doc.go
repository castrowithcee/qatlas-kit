// Package vault stores an application's secrets in an age-encrypted directory unlocked by a passphrase, a
// recovery key or a machine key.
//
// # Layout
//
// A vault is one directory. The application names its files in Files; the kit has no default names. The
// vault's own private key is a Key: every vault this version creates, with Create, CreateWithUndo or Encrypt,
// has a hybrid post-quantum key (ML-KEM-768 with X25519, AGE-SECRET-KEY-PQ-1), and a vault an earlier version
// created has an X25519 key (AGE-SECRET-KEY-1) until an unlock moves it to a hybrid key (see Unlocking). The
// key file holds the private key, encrypted to the passphrase with age's scrypt
// recipient. The key files of the recovery key and the machine key hold the same private key, each encrypted
// to its key, an age identity of the vault key's kind, and to the vault's own recipient, so the unlocked
// vault reads the file before it replaces it. Every key file of a hybrid vault is an age identity file whose
// first line, a comment to age, carries the format number 3, which earlier versions refuse as newer. In an
// X25519 vault the key file holds the bare key, as every earlier version reads it, also after a change or
// reset of the passphrase, and the other two carry the format number 2. The recipient file holds the matching
// public key as age text, age1pq1 for a hybrid key and age1 for an X25519 key. The document file holds the
// application's document, encrypted to that recipient. Because the recipient is public, an entry can be added
// without the passphrase: AddPending encrypts it to the recipient into the pending directory, and the next
// Unlock hands every pending entry to the application's MergeFunc and writes the merged document before it
// removes the merged files. An unlocked vault merges selectively without the passphrase: ReadPending reads
// the entries, and Update hands them with the document to the application, writes the document it returns
// once and only then removes the entries it reports; if a removal fails, Update puts everything back, because
// an entry left behind would merge again. Update works on an unencrypted vault as well, with its plain
// document and no pending entries. Sealed files are further documents encrypted to the recipient, such as
// settings. A change of passphrase rewraps only the key file, so the recovery key and the machine key stay
// valid. Every file is a plain age file, so the age tool can decrypt it in an emergency.
//
// An X25519 vault can move to a hybrid key in steps, each of which leaves it readable, and two key files that
// the application names in Files, both required, carry it across: the bridge file (Files.Bridge) holds the
// hybrid key encrypted to the X25519 key, so a key file that still holds the X25519 key leads to the hybrid
// one, and the previous key file (Files.PreviousKey) holds the X25519 key encrypted to the hybrid key, for
// what was encrypted to it or derived from it. Both are age identity files in the format of the key files, 3
// for the bridge and 2 for the previous key. The bridge file is needed only while a key file holds the X25519
// key; the previous key file stays.
//
// The document is the application's: the kit requires only a JSON object whose integer member "schema"
// is one of Options.Schemas.
//
// Status reports without a passphrase whether the vault key, the recovery key and the machine key are
// current (hybrid), stale (X25519) or absent, as KeyCurrent, KeyStale and KeyAbsent. The vault key's kind is
// the prefix of the recipient file, that of the other two the recipient stanzas in the plain header of their
// files, and a key a vault does not name or does not have is absent, as every key of an absent or
// unencrypted vault. A header that is no age header, has an unknown stanza or mixes both kinds is ErrDamaged.
// A stale key still unlocks the vault.
//
// # Modes
//
// A vault is encrypted unless the application enables the unencrypted mode. Then CreateUnencrypted stores the
// document as plain JSON, and Encrypt and Decrypt switch between the modes. Decrypt verifies the passphrase,
// merges every pending entry and removes the other key files, the bridge and previous key files and the
// sealed files with the key. From the written plain document on the switch is done: a pending entry that
// cannot be removed stays unreadable and still counts in Status.Pending, and RemovePending removes it.
//
// # Unlocking
//
// A vault unlocks with its passphrase (Unlock), with its recovery key (UnlockWithRecoveryKey) or with its
// machine key (UnlockWithMachineKey), each alone. Both keys are age identities of the vault key's kind,
// hybrid for a hybrid vault and X25519 for an X25519 vault, because age encrypts no file to both kinds
// together. The recovery key is a person's and counts as much as the passphrase: NewRecoveryKey creates one
// at full strength and returns it once for the application to show; the person types it like the passphrase,
// also for ResetPassphrase after the passphrase is forgotten. The machine key is for a service that unlocks
// without a person, such as after a restart: NewMachineKey returns it once as an age identity file, and the
// application keeps it where only its service reads it and passes its bytes to UnlockWithMachineKey, an
// explicit call that needs no terminal. Where the machine key is kept and who may read it is the
// application's. NewRecoveryKey and NewMachineKey replace an earlier key of their kind, RemoveRecoveryKey and
// RemoveMachineKey remove it, and all four need the vault unlocked, except RemoveMachineKey, which also takes
// the machine key from a locked vault, such as one another process holds open.
//
// Unlock leaves an unlocked vault as it is without checking the passphrase, so its success proves nothing
// about the passphrase. An application that takes the passphrase as proof of a person calls UnlockVerified,
// which checks it in every case, or VerifyPassphrase.
//
// # Secrets as bytes
//
// Every operation that takes a passphrase or a recovery key has a variant that takes it as bytes, so an
// application that holds the secret in a buffer it overwrites need not copy it into a string, which Go cannot
// overwrite: CreateBytes, CreateWithUndoBytes, UnlockBytes, UnlockVerifiedBytes, UnlockWithRecoveryKeyBytes,
// EncryptBytes, DecryptBytes, ChangePassphraseBytes, VerifyPassphraseBytes and ResetPassphraseBytes, and
// ReadPassphraseBytes for ReadPassphrase. A variant behaves exactly like its string method. The caller keeps
// the slice it passes: the vault never changes it and never keeps it beyond the call. Every copy the vault
// makes of a secret is bytes and is overwritten after use, also in the string methods, which copy their
// argument first. ReadPassphrase overwrites the buffer it read, and the caller of ReadPassphraseBytes owns
// that buffer and overwrites it. The one limit is age: it takes a passphrase for scrypt, and a recovery key
// to parse, as a string, so the copy made at that call cannot be overwritten, and a string a caller passes
// stays in its hands as well.
//
// Every way of unlocking opens a vault in each state of its move from its X25519 key X to a hybrid key H: a
// key file that holds X leads through the bridge file to H, H leads through the previous key file to X, and
// once both are known the document, the sealed files and the pending entries decrypt with either key,
// whichever they were encrypted to. A previous key file that H opens must hold X itself, or it is ErrDamaged.
// While the recipient is still X, a bridge file that no previous key file confirms, as an interrupted start
// leaves it, leads to its H as well, and a previous key file alone opens with X alone. Anyone who can write
// the directory can encrypt a key of their own to the recipient of X, but the vault does not protect against
// such an attacker (see Always enforced), so the bridge file alone suffices there. Once the recipient is H,
// a key file that holds X without a bridge file is ErrKeyMismatch, and with one that no previous key file
// confirms ErrDamaged. Following both files reads them and writes nothing. The vault's Key is then H with X as
// Key.Previous, which the application uses for what it derived from X: DeriveKey, MAC and VerifyMAC use H
// alone, and VerifyMACWithOptions with AllowPreviousKey also accepts a check value of X, for content sealed
// before the move until the application seals it anew. Key.Text carries X on a second line, so Snapshot,
// OpenWithIdentity, ReadSealedWithIdentity and a process handover keep it. Key files and new recovery and
// machine keys follow the recipient file: they hold X while it is X's.
//
// Every unlock moves a vault with an X25519 key X to a hybrid key H, one atomic write per step under the same
// locks as every other write: it creates the bridge file or takes H from it, writes the previous key file,
// encrypts each sealed file and then the document to H, writes the recipient of H and, only with the
// passphrase, the key file in format 3. The recovery and machine key files stay as they are and keep
// unlocking. Each step leaves a state every key opens, and the next unlock goes on from the first step not
// done, with the same H; a step that fails ends the move but not the unlock. Only one process can create the
// bridge file, as a hard link, so a vault gets one H also when two processes without Files.Lock unlock it at
// once: the other takes H from the bridge file. A file system without hard links keeps X.
//
// UnlockedFromX25519 tells after an unlock with the passphrase whether the key file it opened still held X, for
// an application that takes over content of an older format once, during the move. It rests on the decrypted key
// file alone, so deleting or replacing the recipient, bridge and previous key files of a moved vault never makes
// it true, whereas Status.Key, Status.Bridge and those files can be changed without a secret. It is true again
// on the next unlock while the move has not reached the key file, so the application's step must be repeatable.
// An older copy of the vault's own key file does hold X: someone who kept one and puts back the files that
// belong to it makes it true again. It is false for every other way of opening a vault and for a new one.
//
// The bridge file goes once no key file holds X: on an unlock with the passphrase, or on ChangePassphrase,
// ResetPassphrase, NewRecoveryKey, NewMachineKey, RemoveRecoveryKey or RemoveMachineKey once the key file
// holds H, as this value knows from the passphrase, and the recovery and machine key files hold H or are
// missing. New recovery and machine keys of a moved vault are hybrid. A service that unlocks with its machine
// key leaves the bridge file until a person enters the passphrase and both keys are renewed or removed. Until
// it is gone, H is only as safe as X; Status.Bridge tells. The previous key file stays. No vault moves and no
// bridge file goes while a Checkpoint of the value is open, since its restore puts back the key, recipient
// and document files but not the others. OpenWithIdentity and ReadSealedWithIdentity never move a vault. An
// earlier version does not read a moved vault.
//
// ReadPassphrase reads the passphrase without echo from the controlling terminal. ReadHidden does the same
// for a secret typed while something else may answer first: as soon as ctx ends it gives the terminal its
// echo back and returns ctx.Err(). ReadConfirm asks a yes-or-no question. A Vault holds the
// key and the decrypted document in memory until Forget; the undo of CreateWithUndo holds the key beyond
// Forget until it has taken effect or the application lets it go. Snapshot hands the key and the document
// to a process that keeps the vault open, and OpenWithIdentity reopens it from the key alone. Key.Text and
// ParseKey carry a key of either kind between programs, which tell its kind by its prefix; formatting a Key
// shows nothing of it.
// ReadSealedWithIdentity reads one sealed file with the key alone and never touches the document, so a
// damaged document does not stop it. Checkpoint records the vault files and pending entries and returns a
// function that restores them without the passphrase, also an entry merged since. Update and WriteWithUndo
// return the undo of their own change, encrypted or unencrypted: it puts back the document file and the
// pending files that operation removed, byte for byte, and leaves every other entry pending.
// CreateWithUndo and CreateUnencryptedWithUndo return an undo that takes the created document out of the
// document on disk through Options.Revert, also after Forget and without the passphrase, and leaves the
// vault, its pending entries and every change since; it holds no plaintext.
//
// # Always enforced
//
// Every file is read only if nobody but the user can reach it: on Unix its mode grants nothing to group
// or others, on Windows its owner and ACL admit only the user, the system and the Administrators group.
// Otherwise a PermissionError names the file and the command that makes it private. The directory is
// created 0700 and every file 0600, or with an ACL for the user alone, and every write replaces its target
// atomically through a temporary file beside it. A Create, Encrypt or Unlock that is interrupted leaves
// the previous state readable: the key file is written after the document, and pending files are removed
// only after the merged document is written. A Decrypt that is interrupted after it wrote the plain
// document leaves the unencrypted state, with whatever encrypted files it had not removed yet; it reports
// the files it failed to remove together.
//
// The document must be a JSON object whose integer member "schema" is one of Options.Schemas. Every read and
// write refuses any other. A document file of 0 bytes, plain or decrypted, is ErrDamaged unless
// Options.EmptyDocument is set. Blanks alone stay damaged, and no write accepts 0 bytes.
//
// Writes are serialized within one Vault value. A write of an unlocked value whose files another writer
// switched to unencrypted or to a new key meanwhile fails with ErrSwitched. Write and WriteWithUndo replace
// the whole document and merge nothing. Update writes the document it returns once and only then removes the
// entries it reports; if a removal fails, it puts everything back, because an entry left behind would merge
// again.
//
// A person unlocks, or a service with a machine key created expressly for it. A vault always keeps its
// passphrase: Create and Encrypt need one, nothing removes it or sets it empty, and a recovery key or a
// machine key is only added to an unlocked vault, so no vault opens with a machine key alone. ReadPassphrase,
// ReadHidden and ReadConfirm refuse with ErrNoTerminal when no standard stream is a terminal, so an agent or
// a CI job is never asked, and show control characters in the prompt as escapes. A person types the
// passphrase and the recovery key through them; the kit reads neither from any other stream.
//
// A result of Options.SwitchFilter that fails the schema check, like a filter error, writes nothing: Encrypt
// leaves no key file and keeps the plain document, Decrypt keeps the encrypted files and the pending entries
// as they were. Decrypt refuses a vault whose document file is missing, because a file that is only temporarily missing
// would be unreadable once the key is gone. An application that means to turn such a vault into an empty
// plain one says so itself: Unlock, Write an empty document when Document returns nil, then Decrypt.
//
// A wrong passphrase reports ErrWrongPassphrase, a wrong recovery key ErrWrongRecoveryKey, a wrong machine
// key ErrWrongMachineKey, a key of a kind the vault does not have ErrNoKey, a key file that does not match
// the recipient file ErrKeyMismatch, a key file in a newer format ErrUnsupportedKeyFormat, and a file that
// does not decrypt or decode ErrDamaged. A key file in a newer format is never replaced or removed. A problem
// with the document, on read or write, is a *DocumentError that names the file and tells Kind
// (DocumentDecrypt, DocumentDecode or DocumentSchema) and, for DocumentSchema, the Version found, 0 for a
// JSON object without a schema; it wraps ErrDamaged or ErrUnsupportedSchema. A file that does not decrypt,
// whether the document, a sealed file or a pending entry, is a *DocumentError of Kind DocumentDecrypt whose
// Cause is CauseWrongKey (an age file for another key), CauseNotAge (not an age file, such as a plain text
// file) or CauseDamaged (a damaged or altered age file, and any failure that cannot be told apart safely).
// Each cause has a fixed message of its own. The library's own messages, file contents and keys never appear
// in an error.
//
// The scrypt work factor of a new key is at least DefaultWorkFactor and at most MaxWorkFactor. A lower one is
// accepted only in test binaries.
//
// ReadSealedWithIdentity binds the key to the recipient file and reports ErrAbsent when that file is missing.
// Anyone who can write the directory can encrypt to the public recipient, so a sealed file whose content
// must come from the vault itself carries a check value: MAC and VerifyMAC compute it with a key derived
// by DeriveKey from the private key and a label the application chooses for each use. A replaced
// recipient file makes the next Unlock fail with ErrKeyMismatch, but pending entries written before then
// were encrypted to it.
//
// The vault protects against accidental reading by other processes of the same user and against secrets
// in files, history and the process list. It does not protect against a deliberate attacker with the
// user's rights or with administrator rights.
//
// # Options
//
//   - Files.RecoveryKey: names the key file of the recovery key and enables NewRecoveryKey,
//     UnlockWithRecoveryKey, ResetPassphrase and RemoveRecoveryKey. Default: these fail with ErrKeyDisabled.
//   - Files.MachineKey: names the key file of the machine key and enables NewMachineKey, UnlockWithMachineKey
//     and RemoveMachineKey. Default: these fail with ErrKeyDisabled, and no service unlocks without a person.
//   - Files.Plain: names the file of the unencrypted mode and enables CreateUnencrypted, Encrypt and Decrypt.
//     Default: the vault is always encrypted and these fail with ErrUnencryptedDisabled.
//   - Files.Lock: names a lock file that every write of the document, the key or the recipient holds
//     exclusively across processes, reading what it changes from disk under the lock, so no write rests on a
//     state read before it. Update then works as compare-and-swap: its UpdateFunc sees the document on disk
//     and returns ErrNoChange to write nothing when the value it expects has moved on. Undo and restore take
//     back only this value's change: they put bytes back only while nobody else wrote the document since, and
//     otherwise hand the change to Options.Revert; restore removes only the pending entries this value added.
//     Default: writes are serialized within one Vault value alone, and Checkpoint's restore removes every
//     pending entry it did not record, also one another process added.
//   - Options.Revert: with Files.Lock, takes this value's change out of a document another writer changed
//     since, for an undo or a restore. The undo of CreateWithUndo and CreateUnencryptedWithUndo always uses
//     it, so both need it and Files.Lock and otherwise fail with ErrCreateUndoNeedsRevert and write nothing.
//     Default: those fail with ErrConflict and write nothing.
//   - Options.Merge: merges pending entries into the document on unlock. Default: a vault with pending entries
//     does not unlock.
//   - Options.SwitchFilter: receives the document on Encrypt and Decrypt and returns what is carried over, so
//     the application carries over only what it allows. Default: the document is carried over unchanged.
//   - Options.EmptyDocument: the document a document file of 0 bytes reads as; New refuses one that fails the
//     schema check. Default: such a file is ErrDamaged.
//   - Options.WorkFactor: raises the scrypt work factor of a newly wrapped key. Default: DefaultWorkFactor.
//   - Options.RetryFiles: repeats a file operation that fails because another process holds the file for a
//     moment, such as a sharing violation on Windows, after the waits of fileretry.DefaultDelays, 2.775 s at
//     most per operation: stat, read, listing the pending directory, replace and remove. A missing file is
//     never repeated, nor is the lock file or writing the temporary file. Default: every failure is returned
//     at once.
//   - ExemptFromCheckpoints, passed to UpdateWithOptions: keeps the restore of every open Checkpoint of this
//     value from taking this update or its undo back; the checkpoint counts it as another writer's write, so
//     its restore needs Options.Revert to take this value's other writes back and leaves the document alone
//     when there are none. A restore after a Create, CreateUnencrypted, Encrypt, Decrypt or ChangePassphrase
//     of this value fails with ErrConflict once such an update happened. It needs Files.Lock; without it the
//     update fails with ErrExemptNeedsLock and writes nothing. Default: every open checkpoint takes the
//     update back.
//   - AllowMissingRecipient, passed to ReadSealedWithIdentityOptions: reads the sealed file with the key alone
//     when the recipient file is missing, and then the authenticity of the content is the application's to
//     check. Default: ReadSealedWithIdentity reports ErrAbsent in that case.
package vault
