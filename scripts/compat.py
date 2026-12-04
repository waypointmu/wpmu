#!/usr/bin/env python3
"""wpmu compatibility gate.

Runs TF case files through a client binary (wpmu, or the baseline gtf) inside a pty and
compares what the cases echo with golden outputs recorded from the baseline: gtf at
commit dc4b40a, the client as it was when the WaypointMU overhaul started. Any
difference fails the gate unless the case is listed in testdata/compat/deviations.txt.

  scripts/compat.py --record --bin /path/to/gtf-dc4b40a   # write goldens
  scripts/compat.py --bin ./wpmu                          # check against goldens
"""
import argparse, difflib, os, pty, select, shutil, signal, socket, subprocess, sys, tempfile, threading, time

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
CDIR = os.path.join(ROOT, 'testdata', 'compat')


IAC, DONT, DO, WONT, WILL = 255, 254, 253, 252, 251
NAMES = {DONT: 'DONT', DO: 'DO', WONT: 'WONT', WILL: 'WILL'}


class FakeGame:
    """A scripted telnet game for cases that start with ';;compat-server'. It greets, agrees to
    every ECHO request (DO ECHO -> WILL ECHO, DONT ECHO -> WONT ECHO), refuses every other option,
    and logs the ECHO requests it received so the gate checks what the client sent."""

    def __init__(self, body=''):
        # ';;compat-offer: N' makes the game offer option N (IAC WILL N) and log the answer;
        # ';;compat-send: TEXT' lines are sent after the greeting (\\e is ESC).
        self.offer = [int(l.split(':', 1)[1]) for l in body.splitlines() if l.startswith(';;compat-offer:')]
        self.extra = [l.split(':', 1)[1].lstrip(' ').replace('\\e', '\x1b') for l in body.splitlines() if l.startswith(';;compat-send:')]
        # ';;compat-recvlog' makes the game log every text line the client sends it
        self.recvlog = any(l.startswith(';;compat-recvlog') for l in body.splitlines())
        # ';;compat-on: CUE => LINE|LINE' makes the game send those lines when the client sends CUE
        self.on = {}
        for l in body.splitlines():
            if l.startswith(';;compat-on:'):
                cue, _, reply = l.split(':', 1)[1].partition('=>')
                self.on[cue.strip()] = [r.strip().replace('\\e', '\x1b') for r in reply.split('|')]
        self.conn = None
        self.text = b''
        self.sock = socket.socket()
        self.sock.bind(('127.0.0.1', 0))
        self.sock.listen(1)
        self.port = self.sock.getsockname()[1]
        self.log = []
        threading.Thread(target=self.serve, daemon=True).start()

    def serve(self):
        try:
            c, _ = self.sock.accept()
        except OSError:
            return
        self.conn = c
        c.sendall(b'Welcome to the fake game.\r\n')
        for opt in self.offer:
            c.sendall(bytes([IAC, WILL, opt]))
        for line in self.extra:
            c.sendall(line.encode() + b'\r\n')
        buf = b''
        while True:
            try:
                data = c.recv(4096)
            except OSError:
                return
            if not data:
                return
            buf += data
            while True:
                i = buf.find(bytes([IAC]))
                plain = buf if i < 0 else buf[:i]
                if plain:
                    self.take_text(plain)
                    buf = buf[len(plain):]
                    i = 0 if i >= 0 else -1
                if i < 0 or len(buf) < i + 2:
                    buf = buf[i:] if i >= 0 else b''
                    break
                cmd = buf[i + 1]
                if cmd in NAMES:
                    if len(buf) < i + 3:
                        buf = buf[i:]
                        break
                    opt = buf[i + 2]
                    buf = buf[i + 3:]
                    if opt in self.offer:
                        self.log.append('server got %s %d' % (NAMES[cmd], opt))
                    elif opt == 1:
                        self.log.append('server got %s ECHO' % NAMES[cmd])
                        if cmd == DO:
                            c.sendall(bytes([IAC, WILL, 1]))
                        elif cmd == DONT:
                            c.sendall(bytes([IAC, WONT, 1]))
                    elif cmd == DO:
                        c.sendall(bytes([IAC, WONT, opt]))
                    elif cmd == WILL:
                        c.sendall(bytes([IAC, DONT, opt]))
                else:
                    buf = buf[i + 2:]

    def take_text(self, data):
        self.text += data
        while b'\n' in self.text:
            ln, self.text = self.text.split(b'\n', 1)
            ln = ln.rstrip(b'\r').decode('utf-8', 'replace')
            if ln in self.on:
                for r in self.on[ln]:
                    self.conn.sendall(r.encode() + b'\r\n')
                continue
            if self.recvlog:
                self.log.append('server got line: ' + ln)

    def close(self):
        self.sock.close()


REPO = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))

def run(binary, case, timeout):
    # Every path the client prints (startup messages, "% Loading commands from ...", warnings naming
    # the case file) has the same length on every machine: the run directory is under /tmp, not the
    # OS temp directory ($TMPDIR is /var/folders/... on macOS, longer in sandboxes), and the
    # libraries are reached through links in it rather than through the checkout's own path. A longer
    # path wraps those lines onto more screen rows, which fills the window during startup and
    # changes what moresize(), morescroll() and nactive() report (the term case).
    d = tempfile.mkdtemp(prefix='compat-', dir='/tmp' if os.path.isdir('/tmp') else None)
    os.symlink(os.path.join(REPO, 'gtflib'), os.path.join(d, 'gtflib'))
    os.symlink(os.path.join(REPO, 'testdata', 'libs'), os.path.join(d, 'libs'))
    home, out, src = os.path.join(d, 'home'), os.path.join(d, 'out'), os.path.join(d, 'case.tf')
    os.mkdir(home)
    # Cases write their scratch files under /tmp/. Each run gets its own directory instead, so
    # two gate runs at once cannot clobber each other's files; output naming it is mapped back
    # to /tmp/, so goldens stay the same on every machine.
    scratch = os.path.join(d, 'tmp')
    os.mkdir(scratch)
    body = open(case).read().replace('/tmp/', scratch + '/')
    game = FakeGame(body) if body.startswith(';;compat-server') else None
    with open(src, 'w') as f:
        f.write('/test _o := tfopen("%s", "w")\n' % out)
        f.write('/set compat_out=%s\n' % out)  # cases print <out> for it, so goldens do not depend on the OS temp path
        f.write('/def -i echo = /test tfwrite(_o, {*})\n/def -i E = /test tfwrite(_o, {1})\n')
        if game:
            f.write('/set compat_port=%d\n' % game.port)
        f.write(body)
        if not game:  # a server case ends itself (its steps run on timers)
            f.write('\n/test tfclose(_o)\n/quit\n')
    env = {k: v for k, v in os.environ.items() if not k.startswith(('GTF_', 'WPMU_', 'TF'))}
    env.update(HOME=home, TERM='xterm-256color', COLUMNS='100', LINES='30', LANG='en_US.UTF-8',
               TZ='UTC', XDG_CONFIG_HOME=os.path.join(home, '.config'))
    # Libraries live outside the binary (waypointmu ruling R6): the pinned copies in the repository,
    # never the network. tf-lib through -L, wpmu's own scripts through WPMU_LIBDIR, the other libraries
    # (cmcp-0.2, wpmu-ui, mudlet-lua) through WPMU_SCRIPTLIBS, so the first-run download prompt never appears.
    env['WPMU_LIBDIR'] = os.path.join(d, 'gtflib')
    env['WPMU_SCRIPTLIBS'] = os.path.join(d, 'libs')
    m, s = pty.openpty()
    try:
        import fcntl, struct, termios
        fcntl.ioctl(s, termios.TIOCSWINSZ, struct.pack('HHHH', 30, 100, 0, 0))
    except Exception:
        pass
    # --no-stdlib: never cairn-tf (WaypointMU's TF boot library, waypointmu docs/design/08): its key
    # bindings take macro numbers, which renumber TF's own output against the gtf baseline. The
    # pinned libraries in testdata/libs include it, so this must stay explicit; the Go test
    # TestCompatNeverLoadsCairn checks it.
    # --no-buffer: compatibility runs never open or write the persistent scrollback (buffer.go)
    p = subprocess.Popen([binary, '--no-stdlib', '--no-buffer', '-n', '-L' + os.path.join(d, 'libs', 'tf-lib'), '-c', '/load ' + src], stdin=s, stdout=s, stderr=s,
                         env=env, cwd=d, start_new_session=True)
    os.close(s)
    end = time.time() + timeout
    tail = b''  # the last of what the client wrote to its terminal, shown if it hangs
    while p.poll() is None and time.time() < end:
        r, _, _ = select.select([m], [], [], 0.1)
        if r:
            try:
                tail = (tail + os.read(m, 65536))[-4096:]
            except OSError:
                break
    timed_out = p.poll() is None
    if timed_out:
        os.killpg(p.pid, signal.SIGKILL)
        p.wait()
    os.close(m)
    text = open(out, errors='replace').read() if os.path.exists(out) else '<no output>\n'
    text = text.replace(scratch + '/', '/tmp/')
    if game:
        game.close()
        text += ''.join(l + '\n' for l in game.log)
    if timed_out:
        text += '<timeout>\n'
        # not part of the compared output: printed so a hang on CI can be diagnosed
        sys.stderr.write('--- %s timed out after %ss; last terminal output:\n%s\n---\n' % (
            os.path.basename(case), timeout, tail.decode('utf-8', 'replace')))
    shutil.rmtree(d, ignore_errors=True)
    return text


def deviations():
    p = os.path.join(CDIR, 'deviations.txt')
    names = {}
    if os.path.exists(p):
        for line in open(p):
            line = line.strip()
            if line and not line.startswith('#'):
                name, _, why = line.partition(' ')
                names[name] = why.strip()
    return names


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument('--bin', required=True, help='client binary to run')
    ap.add_argument('--record', action='store_true', help='write goldens from --bin (the baseline)')
    ap.add_argument('--timeout', type=float, default=20)
    ap.add_argument('--set', default='gtf', choices=['gtf', 'wpmu-only'],
                    help='gtf: cases with goldens from gtf at dc4b40a (the TF gate); wpmu-only: cases for what gtf '
                         'never had (Lua, the trigger dispatch), goldens recorded from wpmu and reviewed')
    ap.add_argument('cases', nargs='*', help='case files (default: testdata/compat/cases/*.tf)')
    a = ap.parse_args()
    base = CDIR if a.set == 'gtf' else os.path.join(CDIR, 'wpmu-only')
    cases = a.cases or sorted(os.path.join(base, 'cases', f) for f in os.listdir(os.path.join(base, 'cases')) if f.endswith('.tf'))
    gdir = os.path.join(base, 'golden')
    os.makedirs(gdir, exist_ok=True)
    dev = deviations() if a.set == 'gtf' else {}
    bad = ok = known = 0
    for c in cases:
        name = os.path.splitext(os.path.basename(c))[0]
        got = run(os.path.abspath(a.bin), c, a.timeout)
        gp = os.path.join(gdir, name + '.out')
        if a.record:
            open(gp, 'w').write(got)
            continue
        if not os.path.exists(gp):
            bad += 1
            print('MISSING golden', name)
            continue
        want = open(gp).read()
        if got == want:
            if name in dev:
                print('STALE deviation (output now matches):', name)
            ok += 1
            continue
        if name in dev:
            known += 1
            print('DEVIATION', name, '-', dev[name])
            continue
        bad += 1
        print('DIFF', name)
        sys.stdout.writelines(difflib.unified_diff(want.splitlines(True), got.splitlines(True), 'baseline', 'wpmu'))
    if a.record:
        print('recorded %d goldens' % len(cases))
        return 0
    print('%d match, %d documented deviations, %d unexpected' % (ok, known, bad))
    return 1 if bad else 0


if __name__ == '__main__':
    sys.exit(main())
