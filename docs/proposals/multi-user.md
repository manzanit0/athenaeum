# Athenaeum multi-user mode: user journeys

Proposal, not built.

## Summary

Multi-user mode adds accounts with two fixed roles, Admin and Reader, behind one environment variable; with the variable unset, Athenaeum behaves exactly as it does today and the macOS app is untouched.

- **Readers** get the shelf of every library, the in-browser reader and downloads. Every control they cannot use is absent, not greyed out.
- **Admins** keep today's interface and gain one section, Users, plus an account menu.
- **An admin adds each person** and hands them a generated temporary password, which they replace at first sign-in. Nothing depends on a mail server.
- **Seven journeys are new**: first-run setup, adding someone, signing in for the first time, reading and downloading as a reader, managing users, the admin's day to day, and looking after your own account.

The pictures are mock-ups made by editing the running pages with a sample library, so type, spacing and colour are the application's own. Names and dates in them are made up.

## What comparable apps do

Nine self-hosted library and media servers converge on the same few choices: a first-run screen that creates the admin, accounts made by an admin without email, a short list of roles with download as its own permission, and disabling kept apart from deleting. Findings are from each project's own documentation, read on 4 December 2026.

| App | First admin | Adding people | Permissions | Stop someone signing in |
| --- | --- | --- | --- | --- |
| [Calibre-Web](https://github.com/janeczku/calibre-web/blob/master/README.md) | Shipped default `admin` / `admin123` | Admin creates; public sign-up [needs SMTP](https://github.com/janeczku/calibre-web/wiki/Configuration) | Nine flags, including download, upload, edit, delete | Not documented |
| [Kavita](https://wiki.kavitareader.com/guides/admin-settings/users/) | Not documented | Invitation; without email the admin sets username and password | Eight role checkboxes, including Download and Read Only | Remove the Login role, data kept |
| [Komga](https://komga.org/docs/guides/user-accounts) | First visit creates an account | Admin creates | Administrator, Page Streaming, File Download | Delete only, read progress lost |
| [Audiobookshelf](https://www.audiobookshelf.org/guides/users/) | Root account, not editable by admins | Admin creates | Four account types setting defaults for download, update, delete, upload | Disable, account kept |
| [Jellyfin](https://jellyfin.org/docs/general/server/users/adding-managing-users/) | [Setup wizard](https://jellyfin.org/docs/general/post-install/setup-wizard/) | Admin creates | Per-user toggles, including media downloads and deletion | Disable, sessions ended at once |
| [Grimmory](https://grimmory.org/docs/tools/user-management/) | [Setup wizard](https://grimmory.org/docs/getting-started) | Admin creates with a password | About 25 checkboxes | Not documented |
| [Immich](https://docs.immich.app/administration/user-management) | First account to register | Admin creates; email only if SMTP is set | Admin or user | Delete, data kept 7 days |
| [Navidrome](https://www.navidrome.org/docs/getting-started/) | "Create Admin" screen on first visit | Admin creates | Admin or user, plus a server-wide [downloads switch](https://www.navidrome.org/docs/usage/configuration/options/) | Not documented |
| [Paperless-ngx](https://raw.githubusercontent.com/paperless-ngx/paperless-ngx/main/docs/configuration.md) | Environment variables at start | Admin creates | Per object type: view, add, change, delete | Not documented |

### Patterns that hold up

- **A first-run "create admin" screen and no shipped credentials.** Komga, Jellyfin, Grimmory and Navidrome do this, and Immich makes the first account to register the admin. Calibre-Web's default login is the counter-example, with [CVE-2023-2106](https://nvd.nist.gov/vuln/detail/cve-2023-2106) on weak passwords rated 9.8.
- **No dependency on email.** Homelabs rarely have a mail server. Calibre-Web sign-up, Kavita's resend-invite and [Paperless password reset](https://raw.githubusercontent.com/paperless-ngx/paperless-ngx/main/docs/usage.md) all stop working without one.
- **Few roles.** Immich and Navidrome have two. Grimmory's 25 checkboxes and Paperless's per-object grid are built for larger installs than a handful of admins and readers.
- **Disable apart from delete.** Kavita, Audiobookshelf and Jellyfin keep the account; Komga's delete destroys the person's data.
- **"Last active" in the user list.** Kavita shows it with a dot for who is online.
- **Admin-driven password reset.** Kavita users without email ask the admin; Immich's admin reset issues a random password that must be changed at next sign-in.
- **A way back in from outside the interface.** Immich ships [`reset-admin-password` and `grant-admin` commands](https://docs.immich.app/administration/server-commands); Audiobookshelf's [single-sign-on lockout](https://www.audiobookshelf.org/guides/oidc_authentication) otherwise needs a database edit.
- **A single-user switch in the environment.** Paperless has [`PAPERLESS_AUTO_LOGIN_USERNAME`](https://raw.githubusercontent.com/paperless-ngx/paperless-ngx/main/docs/configuration.md); it is the closest precedent for requirement 6.
- **Sign-in throttling on by default.** [Navidrome](https://www.navidrome.org/docs/usage/configuration/options/) allows 5 attempts per 20 seconds per address. Jellyfin locks the account after 3 failures until an admin unlocks it, which OWASP warns can be turned against the user.

### Guidance outside the apps

- **Hide what a role can never use.** GOV.UK: ["Disabled buttons have poor contrast and can confuse some users, so avoid them if possible."](https://design-system.service.gov.uk/components/button/) Smashing Magazine draws the line the same way: disable what the person could act on later, [hide what their permissions rule out](https://smashingmagazine.com/2024/05/hidden-vs-disabled-ux).
- **Passwords**: OWASP's [Authentication Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html) asks for at least 15 characters where there is no second factor, no composition rules, no forced rotation, and the same error for a wrong username and a wrong password.
- **Links that grant access**: the [Forgot Password Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Forgot_Password_Cheat_Sheet.html) asks for random, single-use, expiring tokens, no automatic sign-in afterwards, and other sessions ended.
- **Sessions**: the [Session Management Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html) asks for an HttpOnly, Secure, SameSite cookie, a new session id at sign-in, idle and absolute limits, and sign-out that ends the session on the server.

## Design decisions

Each decision follows a pattern above.

| Decision | What it means here | Precedent |
| --- | --- | --- |
| Two fixed roles | Admin and Reader. No per-user checkboxes, no per-library access. | Immich, Navidrome |
| Download belongs to Reader | Downloading is the reason the role exists, so it is not a separate switch. | Komga, Kavita and Audiobookshelf treat download as the baseline grant |
| Hide, do not disable | A reader's pages contain no admin controls. A control that depends on something changeable, such as a Kindle being plugged in, still shows disabled for admins as it does today. | GOV.UK, Smashing Magazine |
| First-run screen, no default login | The first visit creates the first admin, with no code or default password. Whoever visits first owns the server, so it is set up before it is exposed. | Navidrome, Jellyfin, Komga, Grimmory |
| A library per session | With accounts on, each signed-in person has their own open library. Readers switch between all of them without changing what anyone else sees. | Kavita, Komga and Jellyfin serve several libraries at once |
| Generated temporary passwords | Adding someone, or resetting their password, generates a temporary password shown to the admin once: 80 random bits written as four groups of four characters, such as `k7mq-x2vp-9hnd-w4tz`, which is easy to read out. It works for one sign-in within 7 days, after which the person must choose their own. | Immich's admin reset; Jellyfin, Komga and Grimmory also have the admin issue the password |
| No email anywhere | No SMTP settings, no "forgot password" form. | The SMTP failures above |
| Disable apart from remove | Disabling ends the person's sessions and keeps the account. | Kavita, Audiobookshelf, Jellyfin |
| The last admin is protected | The only remaining admin cannot be demoted, disabled or removed. | Audiobookshelf's root account |
| Recovery from the command line | `athenaeum -reset-password <username>` prints a temporary password, for an admin who is locked out. | Immich server commands |
| Throttle, do not lock | Repeated failed sign-ins are slowed per address and per account. Accounts are never locked out. | Navidrome; OWASP on lockout |
| Cookie sessions | HttpOnly, Secure, SameSite cookie; 30 days idle; ended on the server at sign-out, password change, disable and remove. | OWASP; Gitea's 31-day default |
| Passwords | No rules about length or composition, beyond not being empty: the people on the server are ones its admin chose, and how strong a password to use is left to each of them. One generic error at sign-in, and repeated failures are slowed down. | OWASP for the error; the length rule it asks for was dropped on purpose |

## Who can do what

A reader can do three things with a book: find it, read it and download it. Everything else is the admin's, and with accounts off everyone is in effect an admin, as today.

| Capability | Accounts off | Admin | Reader |
| --- | --- | --- | --- |
| Browse, search and narrow the shelf | Yes | Yes | Yes |
| Read in the browser | Yes | Yes | Yes |
| Download any file of a book | Yes | Yes | Yes |
| Add, edit and delete books, covers and categories | Yes | Yes | No |
| Convert between formats | Yes | Yes | No |
| Restore scanned PDFs with Claude, and hold the API key | Yes | Yes | No |
| Kindle over USB | Yes | Yes | No |
| MEGA sync | Yes | Yes | No |
| Activity | Yes | Yes | No |
| Switch between libraries | Yes | Yes | Yes |
| Add and remove libraries | Yes | Yes | No |
| Add and manage users | Not shown | Yes | No |
| Change own password, sign out | Not shown | Yes | Yes |

Three notes on the table:

- **The server decides, not the page.** Every API route is marked read or admin. A reader calling an admin route gets `403`, whatever the interface shows. Hiding controls is for clarity, not protection.
- **Readers can switch libraries because the open library is per session.** Today the server holds one library open for everyone. With accounts on it opens each library as it is asked for and keeps it open, and every session remembers which one it is looking at. A switch no longer waits for a running job, and jobs keep running in their own library. A new session starts in the library the server was started with; with accounts on, nobody changes that from the interface. With accounts off there is still one open library, as today.
- **Kindle is admin-only rather than reader-with-a-cable.** The Kindle page also imports from and deletes on the device, and a reader at the box can download the file and copy it across.

## The switch

One environment variable, `ATHENAEUM_USERS=1`, turns accounts on; unset, which is the default, the server asks nobody to sign in and serves today's interface unchanged.

|  | `ATHENAEUM_USERS` unset | `ATHENAEUM_USERS=1` |
| --- | --- | --- |
| Sign-in | None | Required for every page and API route except health |
| Top bar | Library, Kindle, MEGA sync, Activity | The same plus Users and an account menu for admins; the library switcher, Library and an account menu for readers |
| First visit | The shelf | The setup screen, until the first admin exists |
| Open library | One, shared by everyone | One per session |
| Who it suits | The macOS app; a server on a trusted network | A server other people reach |

- **The macOS app never sets the variable**, so it cannot show a sign-in screen. It starts the server on `127.0.0.1` with its own environment, and nothing in that path changes.
- **The interface learns the mode from one request.** `GET /api/session` answers `{accounts, setup, user}`: `accounts` says whether the mode is on, `setup` whether the first admin is still to be created, and `user` is `{name, role}` once someone is signed in. It is a route of its own, not a field on `/api/system`, because it has to answer before anyone has signed in. Pages show admin controls when accounts are off or the role is admin, so the accounts-off path renders exactly what it renders today.
- **Accounts live in the home folder, not in a library.** Each library has its own database and can be closed or moved; users and sessions must survive a switch of library. They are not synced to MEGA.
- **Turning the variable off again does not delete anything.** Accounts stay on disk and return when it is turned back on. With it off the server logs a warning at start if it listens on anything other than loopback.
- **Behind a reverse proxy**, the session cookie is marked Secure when the request arrived over HTTPS, as reported by the proxy.

## Journey 1: setting up the server

The person who runs the server turns accounts on and becomes the first admin in one screen.

![The setup screen: a username, a password and one button](multi-user/setup.png)

*The first visit to a server with accounts on and no accounts yet.*

1. They set `ATHENAEUM_USERS=1` and start the server. Until an admin exists, the log says at each start that the first visitor will become one.
2. They open the server's address. Every path leads to the setup screen while there are no accounts.
3. They choose a username and a password, and press "Create admin account".
4. They land on the shelf, signed in as an admin, with the existing library and its books in place.

What can go wrong:

- **Someone else reaches the server first**: they become its admin. The owner finishes this screen before the server is reachable from outside. If it happens anyway, they stop the server, delete the accounts file in the home folder, and the setup screen returns.
- **The setup screen after setup**: it no longer exists; its address shows the sign-in screen.

## Journey 2: adding someone

An admin creates the account, chooses the role, and passes on a temporary password themselves.

![The Add someone dialog over the Users page: a username, and Reader selected](multi-user/add-someone.png)

*Step 2: the username and the role, each with what it allows.*

![The dialog showing the temporary password and a Copy button](multi-user/temporary-password.png)

*Step 3: the temporary password, shown once.*

1. On Users, the admin presses "Add someone".
2. They type a username and choose Reader or Admin. Reader is preselected, and each role says what it allows.
3. "Create account" shows a temporary password with a Copy button. Athenaeum generates it; the admin does not make one up. It is shown only now, and the server keeps only its hash.
4. The admin gives the username and the password to the person by whatever means they already use with them.
5. The account appears under People, marked "temporary password" until the person has signed in and chosen their own.

![The Users page with six people, the newest marked temporary password](multi-user/users.png)

*Step 5: the new account in the list.*

What can go wrong:

- **The username is taken**: the form says so and keeps what was typed.
- **The password is lost, or reaches the wrong person**: "Reset password…" on the row replaces it, and the old one stops working at once.
- **Nobody uses it**: it stops working after 7 days. The account stays, still marked; a reset issues another.

## Journey 3: signing in for the first time

The new person signs in with the temporary password and must choose their own before they see anything else.

![The sign-in screen: username, password, and a line about asking an admin](multi-user/sign-in.png)

*Step 1: signing in. There is no sign-up and no "forgot password" form.*

1. They open the server's address and sign in with the username and the temporary password.
2. Instead of the shelf they get "Choose your password". No other page or API route answers until they have chosen one.
3. They choose a password and land on the shelf. The temporary password is now spent.
4. On later visits, any address shows the sign-in screen first and returns them to the page they asked for.

![Choose your password: a welcome by name, one field and one button](multi-user/choose-password.png)

*Step 2: the only screen a temporary password opens.*

What can go wrong:

- **The temporary password has expired or been replaced**: sign-in fails with the same message as any wrong password, and they ask the admin for another.
- **Wrong username or password**: one message for both, "That username and password do not match".
- **The new password is the temporary one again**: the form says so.
- **Forgotten password**: the sign-in screen tells them to ask an admin, who resets it (journey 5). They then repeat this journey from step 1.
- **A disabled account**: sign-in fails with the same message as a wrong password.

## Journey 4: finding and downloading a book as a reader

A reader sees the shelf with nothing on it they cannot use, and a book page whose main action is the download.

![The shelf as a reader sees it: the library switcher and one section in the top bar, and no Add books button](multi-user/reader-shelf.png)

*Steps 1 and 2: the reader's shelf.*

![The library switcher open for a reader: three libraries and nothing else](multi-user/reader-switcher.png)

*Step 2: the switcher lists the libraries and nothing else.*

1. The shelf opens as it does for an admin: covers or list, search, sort, categories, languages and formats. "Add books", the tick boxes for selecting books and "Manage categories" are absent.
2. The top bar holds the name, the library switcher, the single section Library, and the account menu. The switcher lists every library on the server and changes it for this reader only; "Add or remove libraries…" is absent. There is no Kindle, MEGA sync or Activity.
3. They open a book. The page describes it; there is no "Edit book".
4. Under the cover, the primary button is "Download EPUB", in place of "Send to Kindle". It offers the format most e-readers open: EPUB when the book has one, otherwise the first file listed.
5. "Read in the browser" sits below it, and pressing the cover still opens the reader.
6. The Files list shows every format with its size and its own Download link, for someone who wants AZW3 for a Kindle.

![A book page as a reader sees it: Download EPUB and Read in the browser under the cover](multi-user/reader-book.png)

*Steps 3 to 6: the reader's book page.*

![What a reader sees on an admin section: a line saying it is for admins and a link to the library](multi-user/reader-admin-page.png)

*A reader who follows a link to an admin section.*

What can go wrong:

- **A reader follows a link to an admin page**, such as one an admin shared: the page says the section is for admins and links back to the library. The API answers `403`.
- **A book has only a file that is kept but cannot be opened**, such as Pages: the download button offers that file and "Read in the browser" is absent, as the Read cue is today.
- **The session ends while they browse**: the next action shows the sign-in screen and returns them to where they were.

## Journey 5: managing users

An admin changes a role, issues a password reset, disables or removes someone from one menu on that person's row.

![The Users page with the menu open on one reader's row](multi-user/user-menu.png)

*Step 2: everything an admin can do to an account.*

1. Users lists everyone with their role and when they were last seen, the admin's own row marked "you", and disabled accounts marked as such.
2. The menu on a row offers "Make admin" or "Make reader", "Reset password…", "Disable account" or "Enable account", and "Remove…".
3. A role change applies at once and shows a notice. The person's next page load has the new top bar.
4. "Reset password…" asks for confirmation, then shows a new temporary password in the same dialog as adding someone. The person is signed out everywhere and chooses a new password at their next sign-in.
5. "Disable account" signs the person out everywhere and refuses their sign-in until it is enabled again. It needs no confirmation because it is undone in one press.
6. "Remove…" asks for confirmation, names the consequence, and points to disabling as the gentler choice.

![A dialog asking to confirm removing a user](multi-user/user-remove.png)

*Step 6: removing is the only action here that asks first.*

What can go wrong:

- **The last admin**: on the only admin's row, "Make reader", "Disable account" and "Remove…" are absent, with a line saying another admin is needed first.
- **An admin acting on themselves**: they can demote or remove themselves while another admin exists, after a confirmation that says they will lose access to this page.
- **Every admin locked out**: `athenaeum -reset-password <username>` on the server prints a temporary password.

## Journey 6: an admin's day to day

An admin's pages are today's pages with two additions to the top bar: a Users section and an account menu.

![The admin's top bar with Users added and the account menu open](multi-user/admin-top-bar.png)

*The shelf for an admin: today's page, plus Users and the account menu.*

1. Library, Book, Kindle, MEGA sync, Activity and Libraries look and behave as they do with accounts off.
2. Users sits last in the sections, after Activity.
3. The account menu at the right shows the username and role, with Account and Sign out.
4. The library switcher changes the library for that admin only; everyone else stays where they are.
5. Activity entries gain who started them, so two admins can tell whose conversion or sync a line is.
6. Kindle works for an admin sitting at the server, as today. From elsewhere the page reports that no Kindle is connected, which is true.

Restoring with Claude and its API key, MEGA sign-in and sync, and the rescan stay where they are; they are closed to readers by the route rules, with no change to their pages.

## Journey 7: looking after your own account

Anyone signed in can change their password and sign out, here or everywhere, from one page.

![The Account page: change password and sign out everywhere](multi-user/account.png)

*The Account page, the same for readers and admins.*

1. The account menu opens Account, which names the username and role.
2. Changing the password asks for the current one first, then signs out every other device.
3. "Sign out everywhere" does the same without a new password, for a lost phone or a shared computer.
4. "Sign out" ends this session on the server and shows the sign-in screen.

Usernames cannot be changed, and readers cannot delete their own account; both go through an admin.

## Decisions taken

Four choices were settled on 5 December 2026 and the journeys above follow them. The mode was then built, and four more were settled on 6 December 2026 as it was. One is still open.

| Question | Decision |
| --- | --- |
| Does first-run setup ask for a code from the server log? | No. The first visitor becomes the admin |
| Can a reader use the Kindle? | No. Kindle is admin-only for now |
| Do readers see every library? | Yes. They can switch between all of them |
| Is there a record of who reads or downloads what? | No |
| Must a password have a minimum length? | No. Any password that is not empty is accepted |
| What does a temporary password look like? | Four groups of four letters and digits, not words |
| How does the interface learn who is signed in? | From `GET /api/session`, not from `/api/system` |
| Can the library a new session starts in be changed from the interface? | Not with accounts on. It is the one the server was started with |
| Will readers use e-reader apps such as KOReader? | Open. Assumed: browser only in this version. The alternative is an OPDS feed with a per-user key, as Kavita does |

Left out on purpose: single sign-on and reverse-proxy header sign-in, per-library and per-book access, self-registration, two-factor sign-in, reading progress per reader, and any record of who read or downloaded what.
