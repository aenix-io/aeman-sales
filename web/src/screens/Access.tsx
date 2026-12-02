import { useEffect, useState } from "react";
import { useSales } from "../context";

export function AccessScreen() {
 const { state } = useSales();
 const [policy, setPolicy] = useState("");
 const [review, setReview] = useState("");
 const [message, setMessage] = useState("");
 const allowed = state.can_admin;
 async function load() {
  const responses = await Promise.all([fetch("/api/access/policy"), fetch("/api/access/review")]);
  if (responses.some(r => !r.ok)) throw new Error("Could not read access policy");
  const [p, r] = await Promise.all(responses.map(r => r.json()));
  setPolicy(JSON.stringify(p, null, 2)); setReview(JSON.stringify(r, null, 2));
 }
 useEffect(() => { if (allowed) void load().catch(e => setMessage(String(e))); }, [allowed]);
 async function save() {
  try {
   const body = JSON.stringify(JSON.parse(policy));
   const response = await fetch("/api/access/policy", { method: "PUT", headers: { "Content-Type": "application/json" }, body });
   if (!response.ok) { const problem = await response.json(); throw new Error(problem.detail ?? "Could not save policy"); }
   await load(); setMessage("Access policy saved as a commit.");
  } catch (e) { setMessage(String(e)); }
 }
 if (!allowed) return <p>Admin access required.</p>;
 return <section><h1>Access</h1><p>Map GitHub logins and verified emails to users, then assign roles and administrators. Built-in roles: viewer (view), editor (view and edit). Administrators have all permissions.</p>
 <label htmlFor="policy">Users, identities, roles and bindings (JSON)</label><br />
 <textarea id="policy" rows={24} cols={90} value={policy} onChange={e => setPolicy(e.target.value)} />
 <p><button onClick={() => void save()}>Save policy</button></p><p role="status">{message}</p>
 <h2>Who can do what</h2><pre>{review}</pre></section>;
}
