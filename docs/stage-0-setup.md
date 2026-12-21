# Stage 0: Setup

**Done when:** an empty, signed APT repo is reachable at `https://apt.suep.org`
and a clean Debian 13 can `apt update` against it.

## 1. Build environment (the Tachyon)

The Tachyon runs openSUSE Tumbleweed, so builds happen in a **Debian 13
"trixie" rootful distrobox** (podman via sudo, privileged). It shares `$HOME`,
so the repo checkout is visible inside, and nothing gets installed on
Tumbleweed itself except distrobox and podman.

```sh
git clone https://github.com/thesuepster/SuepOS ~/Projects/SuepOS
cd ~/Projects/SuepOS
build-env/create.sh                                     # one time
distrobox enter --root suepos-build -- bash build-env/check.sh
```

Why rootful: live-build runs debootstrap and chroots, which need real root,
`mknod` and `mount`. Rootless podman can't do that.

**Fallback:** if live-build misbehaves in the container (mount or loop
problems, SELinux denials), build in a small Debian 13 QEMU/KVM VM instead,
with the repo shared over virtiofs. Same scripts, same package list as
`build-env/create.sh`.

## 2. APT signing key

Run **yourself**, on the Tachyon, with an offline USB stick plugged in:

```sh
apt/scripts/gen-signing-key.sh /run/media/$USER/<stick>
```

- The **primary key** (certify only, ed25519, 10 years) is generated in RAM
  (`/dev/shm`) and its secret part is saved **only** on the stick, with a
  revocation certificate. Make a second copy of the stick's folder, then
  unplug it.
- The **signing subkey** (ed25519, 2 years) is also kept in
  your normal gpg keyring (`~/.gnupg`) on the Tachyon, which `publish.sh` signs with.
  If the Tachyon is ever compromised, revoke that subkey with the primary
  from the stick and make a new one; the key users trust doesn't change.
- Only the **public key** lands in the repo (`apt/keys/`). `.gitignore`
  blocks secret-looking files as a second line of defense.
- When the subkey nears expiry (2028), extend it from the stick:
  `gpg --quick-set-expire <FPR> 2y '*'`, then re-export the public key.

## 3. R2 bucket and apt.suep.org

- R2 bucket **`suepos-apt`**, with the custom domain **`apt.suep.org`**
  (Cloudflare adds the DNS record itself). The `r2.dev` URL stays off.
- Upload credentials: an R2 API token with *Object Read & Write* on that
  bucket only, stored in rclone on the Tachyon by `apt/scripts/setup-rclone.sh`.

## 4. Publish and test

Run these on the host, not inside the container. `publish.sh` runs reprepro and
rclone inside `suepos-build` itself, and signs on the host with your gpg.

```sh
apt/scripts/publish.sh      # reprepro export → sign on host → upload to R2
apt/scripts/test-apt.sh     # fresh debian:trixie container runs apt update against apt.suep.org
```

reprepro's database and output live in `~/.local/share/suepos/apt`, outside
the git tree. Package files are uploaded with a long immutable cache, and
`dists/` with a 60-second cache, so a new index never points at a file that
isn't there yet.
