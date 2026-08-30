import { useMemo, useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { api, type ModelMultiplier } from "../lib/api";

type Caps = { vision?: boolean; tools?: boolean; audio_input?: boolean; reasoning?: boolean };

function Badge({ ok, label }: { ok: boolean | undefined; label: string }) {
  if (!ok) return null;
  return (
    <span className="inline-flex items-center rounded bg-blue-500/15 px-1.5 py-0.5 text-[10px] font-semibold text-blue-600 dark:text-blue-400">
      {label}
    </span>
  );
}

export function MultipliersPage() {
  const qc = useQueryClient();
  const list = useQuery({ queryKey: ["multipliers"], queryFn: () => api.listMultipliers() });
  const [filter, setFilter] = useState("");
  const [form, setForm] = useState<{ provider: string; model: string; mult: string } | null>(null);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  const rows = useMemo(() => {
    const q = filter.trim().toLowerCase();
    const base = list.data?.multipliers ?? [];
    if (!q) return base;
    return base.filter((m) => (m.provider + "/" + m.model).toLowerCase().includes(q));
  }, [list.data, filter]);

  const save = useMutation({
    mutationFn: (input: { provider: string; model: string; multiplier: number }) =>
      api.upsertMultiplier(input),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["multipliers"] });
      setForm(null);
      setMsg({ ok: true, text: "Multiplier disimpan." });
    },
    onError: (e: Error) => setMsg({ ok: false, text: "Gagal: " + e.message }),
  });

  const remove = useMutation({
    mutationFn: (m: { provider: string; model: string }) => api.deleteMultiplier(m.provider, m.model),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["multipliers"] });
      setMsg({ ok: true, text: "Dihapus (kembali ke 1.0x)." });
    },
    onError: (e: Error) => setMsg({ ok: false, text: "Gagal hapus: " + e.message }),
  });

  const submit = () => {
    if (!form) return;
    const v = parseFloat(form.mult);
    if (!form.provider.trim() || !form.model.trim() || !isFinite(v) || v <= 0) {
      setMsg({ ok: false, text: "provider, model, dan multiplier > 0 wajib diisi" });
      return;
    }
    save.mutate({ provider: form.provider.trim(), model: form.model.trim(), multiplier: v });
  };

  return (
    <div className="space-y-4">
      <div>
        <h1 className="text-2xl font-semibold">Token Multipliers</h1>
        <p className="text-sm opacity-70">
          Billed tokens = ceil(raw × multiplier). Model tanpa baris dipotong 1.0x.
        </p>
      </div>

      {msg && (
        <div className={msg.ok ? "rounded-lg bg-emerald-500/15 px-3 py-2 text-sm" : "rounded-lg bg-red-500/15 px-3 py-2 text-sm"}>
          {msg.text}
        </div>
      )}

      {form && (
        <div className="rounded-xl border p-4 space-y-3">
          <h2 className="font-semibold">Edit Multiplier</h2>
          <div className="grid gap-2 sm:grid-cols-4">
            <input
              className="rounded border px-2 py-1.5 text-sm font-mono"
              placeholder="provider"
              value={form.provider}
              onChange={(e) => setForm({ ...form, provider: e.target.value })}
            />
            <input
              className="rounded border px-2 py-1.5 text-sm font-mono"
              placeholder="model"
              value={form.model}
              onChange={(e) => setForm({ ...form, model: e.target.value })}
            />
            <input
              className="rounded border px-2 py-1.5 text-sm"
              placeholder="multiplier"
              value={form.mult}
              onChange={(e) => setForm({ ...form, mult: e.target.value })}
              onKeyDown={(e) => e.key === "Enter" && submit()}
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
            onClick={() => { setForm({ provider: "", model: "", mult: "1.0" }); setMsg(null); }}
          >
            + Tambah Multiplier
          </button>
        </div>
      )}

      <div className="rounded-xl border">
        <div className="flex items-center gap-2 border-b px-3 py-2">
          <input
            className="w-full rounded border px-2 py-1 text-sm"
            placeholder="Cari provider/model..."
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
          />
        </div>
        <table className="w-full text-sm">
          <thead>
            <tr className="border-b text-left opacity-70">
              <th className="px-3 py-2">Provider</th>
              <th className="px-3 py-2">Model</th>
              <th className="px-3 py-2">Support</th>
              <th className="px-3 py-2">Multiplier</th>
              <th className="px-3 py-2">Aksi</th>
            </tr>
          </thead>
          <tbody>
            {list.isLoading && (
              <tr><td className="px-3 py-3" colSpan={5}>Memuat...</td></tr>
            )}
            {!list.isLoading && rows.length === 0 && (
              <tr><td className="px-3 py-3" colSpan={5}>Belum ada data.</td></tr>
            )}
            {rows.map((m: ModelMultiplier & { capabilities?: Caps }) => (
              <tr key={m.provider + "/" + m.model} className="border-b">
                <td className="px-3 py-2 font-mono text-xs">{m.provider}</td>
                <td className="px-3 py-2 font-mono text-xs">{m.model}</td>
                <td className="px-3 py-2">
                  <div className="flex flex-wrap gap-1">
                    <Badge ok={true} label="TEXT" />
                    <Badge ok={m.capabilities?.vision} label="VISION" />
                    <Badge ok={m.capabilities?.tools} label="TOOLS" />
                    <Badge ok={m.capabilities?.reasoning} label="REASONING" />
                  </div>
                </td>
                <td className="px-3 py-2 font-semibold">{m.multiplier.toFixed(2)}x</td>
                <td className="px-3 py-2">
                  <div className="flex gap-2">
                    <button
                      className="rounded bg-amber-600/90 px-2 py-1 text-xs text-white"
                      onClick={() => setForm({ provider: m.provider, model: m.model, mult: m.multiplier.toFixed(2) })}
                    >
                      Edit
                    </button>
                    <button
                      className="rounded bg-red-600/80 px-2 py-1 text-xs text-white disabled:opacity-50"
                      disabled={remove.isPending}
                      onClick={() => remove.mutate({ provider: m.provider, model: m.model })}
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
