import { useMemo, useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "../lib/api";

export function MultipliersPage() {
  const qc = useQueryClient();
  const list = useQuery({ queryKey: ["multipliers"], queryFn: () => api.listMultipliers() });
  const [filter, setFilter] = useState("");
  const [provider, setProvider] = useState("");
  const [model, setModel] = useState("");
  const [mult, setMult] = useState("1.0");
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  const rows = useMemo(() => {
    const q = filter.trim().toLowerCase();
    const base = list.data?.multipliers ?? [];
    if (!q) return base;
    return base.filter((m) => (m.provider + "/" + m.model).toLowerCase().includes(q));
  }, [list.data, filter]);

  const save = useMutation({
    mutationFn: () => {
      const v = parseFloat(mult);
      if (!provider.trim() || !model.trim() || !isFinite(v) || v <= 0) {
        throw new Error("provider, model, dan multiplier > 0 wajib diisi");
      }
      return api.upsertMultiplier({ provider: provider.trim(), model: model.trim(), multiplier: v });
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["multipliers"] });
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

      <div className="rounded-xl border p-4 space-y-3">
        <h2 className="font-semibold">Ubah / Tambah Multiplier</h2>
        <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-4">
          <input className="rounded border px-2 py-1.5 text-sm" placeholder="provider (custom-openai-goden-ai)" value={provider} onChange={(e) => setProvider(e.target.value)} />
          <input className="rounded border px-2 py-1.5 text-sm" placeholder="model (glm-5.2)" value={model} onChange={(e) => setModel(e.target.value)} />
          <input className="rounded border px-2 py-1.5 text-sm" placeholder="multiplier (1.3)" value={mult} onChange={(e) => setMult(e.target.value)} />
          <button className="rounded bg-blue-600 px-3 py-1.5 text-sm text-white disabled:opacity-50" disabled={save.isPending} onClick={() => save.mutate()}>
            {save.isPending ? "Menyimpan..." : "Simpan"}
          </button>
        </div>
      </div>

      <div className="rounded-xl border">
        <div className="flex items-center gap-2 border-b px-3 py-2">
          <input className="w-full rounded border px-2 py-1 text-sm" placeholder="Cari provider/model..." value={filter} onChange={(e) => setFilter(e.target.value)} />
        </div>
        <table className="w-full text-sm">
          <thead>
            <tr className="border-b text-left opacity-70">
              <th className="px-3 py-2">Provider</th>
              <th className="px-3 py-2">Model</th>
              <th className="px-3 py-2">Multiplier</th>
              <th className="px-3 py-2">Aksi</th>
            </tr>
          </thead>
          <tbody>
            {list.isLoading && <tr><td className="px-3 py-3" colSpan={4}>Memuat...</td></tr>}
            {!list.isLoading && rows.length === 0 && (
              <tr><td className="px-3 py-3" colSpan={4}>Belum ada data.</td></tr>
            )}
            {rows.map((m) => (
              <tr key={m.provider + "/" + m.model} className="border-b">
                <td className="px-3 py-2 font-mono text-xs">{m.provider}</td>
                <td className="px-3 py-2 font-mono text-xs">{m.model}</td>
                <td className="px-3 py-2">{m.multiplier.toFixed(2)}x</td>
                <td className="px-3 py-2">
                  <button
                    className="rounded bg-red-600/80 px-2 py-1 text-xs text-white disabled:opacity-50"
                    disabled={remove.isPending}
                    onClick={() => remove.mutate({ provider: m.provider, model: m.model })}
                  >
                    Hapus
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
