## Remote operation authorization

This rule covers acting on any machine other than this one: running a command on a remote host, or copying files to or from it. It is guidance, not a sandbox, so nothing else stops a remote step you start.

- Permission to develop locally does not cover other machines. Remote work needs the user's explicit word on three points: the destination, the operation, and the credential/session it runs under.
- If one of the three is absent or unclear, ask the user and carry on with the local part of the task. Do not test the host to find out: a connection or login attempt is already remote activity.
- Leave existing access channels alone unless the user named one for this operation: SSH agents, ControlMaster sockets, saved credentials, logged-in sessions and the like. Do not search for, examine or borrow them; finding one open is not permission to use it.
- What counts is the effect, however it is reached: a direct command, a wrapper, an interpreter, a library call or delegated work. When you delegate, hand over only the scope the user granted, because a delegate never holds more authority than you do.
- Inside the granted scope, go ahead with the remote work. A stricter limit from the user or the runtime still applies, and approval settings stay as they are: if a remote step is refused, report that instead of loosening them.
- Runtime permission prompts are an extra layer, not the user's authorization. Automation modes and remembered approvals can suppress them, and no prompt is guaranteed for a remote action, so a step that ran unprompted was not thereby approved.
