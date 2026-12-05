package server

const approvePage = `<!doctype html><meta charset=utf-8>
<title>KnockBot - allow access?</title>
<style>
 body{font:16px/1.5 system-ui,sans-serif;max-width:34rem;margin:12vh auto;padding:0 1.5rem;
      background:#14110f;color:#efe7dd}
 .k{font-size:2.6rem}
 code{background:#241f1b;padding:.15rem .4rem;border-radius:.3rem;font-size:.85em}
 button{font:inherit;padding:.7rem 1.6rem;border:0;border-radius:.4rem;
        background:#c98a3a;color:#14110f;font-weight:600;cursor:pointer}
 .muted{color:#a0938a;font-size:.9rem}
</style>
<p class=k>&#9994;</p>
<h1>Knock knock</h1>
<p><strong>%s</strong> wants to see your KnockBot agents and add tasks to their lists.</p>
<p class=muted>Scope: <code>%s</code><br>Redirecting to <code>%s</code></p>
<form method=post>
%s
%s
<button type=submit name=approve value=yes>Allow</button>
</form>
%s
`
