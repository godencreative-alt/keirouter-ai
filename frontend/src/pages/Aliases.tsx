import { useMemo, useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "../lib/api";

export function AliasesPage() {
  const qc = useQueryClient();
  const list = useQuery({ queryKey: ["model-aliases"], queryFn: () => api.listModelAliases() });
  const [filter, setFilter] = useState("");
  const [form, setForm] = useState<{ alias: string; target: string } | null>(null);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  const rows = useMemo(() => {
    const q = filter.trim().toLowerCase();
    const base = Object.entries(list.data?.aliases ?? {});
    if (!q) return base;
    return base.filter(([a, t]) => (a + " " + t).toLowerCase().includes(q));
  }, [list.data, filter]);

  const save = useMutation({
    mutationFn: (input: { alias: string; target: string }) => api.setModelAlias(input.alias, input.target),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["model-aliases"] });
      setForm(null);
      setMsg({ ok: true, text: "Alias disimpan." });
    },
    onError: (e: Error) => setMsg({ ok: false, text: "Gagal: " + e.message }),
  });

  const remove = useMutation({
    mutationFn: (alias: string) => api.deleteModelAlias(alias),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["model-aliases"] });
      setMsg({ ok: true, text: "Alias dihapus." });
    },
    onError: (e: Error) => setMsg({ ok: false, text: "Gagal hapus: " + e.message }),
  });

  const submit = () => {
    if (!form) return;
    if (!form.alias.trim() || !form.target.trim()) {
      setMsg({ ok: false, text: "Nama buyer dan target wajib diisi" });
      return;
    }
    save.mutate({ alias: form.alias.trim(), target: form.target.trim() });
  };

  return (
    <div className="space-y-4">
      <div>
        <h1 className="text-2xl font-semibold">Model Aliases</h1>
        <p className="text-sm opacity-70">
          Nama buyer → target provider/model. Buyer fetch <code className="font-mono text-xs">/v1/models</code> dan request memakai nama alias.
        </p>
      </div>

      {msg && (
        <div className={msg.ok ? "rounded-lg bg-emerald-500/15 px-3 py-2 text-sm" : "rounded-lg bg-red-500/15 px-3 py-2 text-sm"}>
          {msg.text}
        </div>
      )}

      {form && (
        <div className="rounded-xl border p-4 space-y-3">
          <h2 className="font-semibold">Edit Alias</h2>
          <div className="grid gap-2 sm:grid-cols-3">
            <input
              className="rounded border px-2 py-1.5 text-sm font-mono"
              placeholder="nama buyer, mis. gdn/deepseek-v4-flash"
              value={form.alias}
              onChange={(e) => setForm({ ...form, alias: e.target.value })}
            />
            <input
              className="rounded border px-2 py-1.5 text-sm font-mono"
              placeholder="target, mis. gr/ghrocx/deepseek-v4-flash"
              value={form.target}
              onChange={(e) => setForm({ ...form, target: e.target.value })}
            />
            <div className="flex gap-2">
              <button
                className="rounded bg-blue-600 px-3 py-1.5 text-sm text-white disabled:opacity-50"
                disabled={save.isPending}
                onClick={submit}
              >
                {save.isPending ? "Menyimpan..." : "Simpan"}
              </button>
              <button className="rounded border px-3 py-1.5 text-sm" onClick={() => setForm(null)}>
                Batal
              </button>
            </div>
          </div>
        </div>
      )}

      {!form && (
        <div className="rounded-xl border p-3">
          <button
            className="rounded bg-emerald-600 px-3 py-1.5 text-sm text-white"
            onClick={() => { setForm({ alias: "", target: "" }); setMsg(null); }}
          >
            + Tambah Alias
          </button>
        </div>
      )}

      <div className="rounded-xl border">
        <div className="flex items-center gap-2 border-b px-3 py-2">
          <input
            className="w-full rounded border px-2 py-1 text-sm"
            placeholder="Cari alias/target..."
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
          />
        </div>
        <table className="w-full text-sm">
          <thead>
            <tr className="border-b text-left opacity-70">
              <th className="px-3 py-2">Nama Buyer</th>
              <th className="px-3 py-2">Target</th>
              <th className="px-3 py-2">Aksi</th>
            </tr>
          </thead>
          <tbody>
            {list.isLoading && (
              <tr><td className="px-3 py-3" colSpan={3}>Memuat...</td></tr>
            )}
            {!list.isLoading && rows.length === 0 && (
              <tr><td className="px-3 py-3" colSpan={3}>Belum ada alias.</td></tr>
            )}
            {rows.map(([alias, target]) => (
              <tr key={alias} className="border-b">
                <td className="px-3 py-2 font-mono text-xs">{alias}</td>
                <td className="px-3 py-2 font-mono text-xs">{target}</td>
                <td className="px-3 py-2">
                  <div className="flex gap-2">
                    <button
                      className="rounded bg-amber-600/90 px-2 py-1 text-xs text-white"
                      onClick={() => setForm({ alias, target })}
                    >
                      Edit
                    </button>
                    <button
                      className="rounded bg-red-600/80 px-2 py-1 text-xs text-white disabled:opacity-50"
                      disabled={remove.isPending}
                      onClick={() => remove.mutate(alias)}
                    >
                      Hapus
                    </button>
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
