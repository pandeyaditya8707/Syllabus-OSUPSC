"use client";

import React, { useCallback, useEffect, useState } from "react";
import { Bookmark, Download, FileUp, Pin, Plus, Search, Trash2 } from "lucide-react";
import { AppShell } from "@/components/layout/AppShell";
import {
  Badge,
  Button,
  Card,
  EmptyState,
  ErrorBanner,
  Input,
  LoadingState,
  Select,
  Textarea,
} from "@/components/ui/primitives";
import { apiFetch, getApiBase, getStoredTokens } from "@/lib/api";
import type { TopicNode, UserNote } from "@/types";

interface UploadedFileMeta {
  id: string;
  original_filename: string;
  size_bytes: number;
  category: string;
  created_at: string;
}

interface BookmarkItem {
  id: string;
  entity_type: string;
  entity_id: string;
  label: string;
  created_at: string;
}

export default function NotesPage() {
  const [notes, setNotes] = useState<UserNote[]>([]);
  const [topics, setTopics] = useState<TopicNode[]>([]);
  const [files, setFiles] = useState<UploadedFileMeta[]>([]);
  const [bookmarks, setBookmarks] = useState<BookmarkItem[]>([]);
  const [search, setSearch] = useState("");
  const [catFilter, setCatFilter] = useState("");

  const [editingId, setEditingId] = useState("");
  const [title, setTitle] = useState("");
  const [topicId, setTopicId] = useState("");
  const [category, setCategory] = useState("personal_notes");
  const [content, setContent] = useState("");
  const [uploadCat, setUploadCat] = useState("personal_notes");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const loadAll = useCallback(async () => {
    const params = new URLSearchParams();
    if (search.trim()) params.set("search", search.trim());
    if (catFilter) params.set("category", catFilter);
    try {
      const [n, t, f, b] = await Promise.all([
        apiFetch<UserNote[]>(`/api/v1/notes?${params.toString()}`),
        apiFetch<TopicNode[]>("/api/v1/topics"),
        apiFetch<UploadedFileMeta[]>("/api/v1/files"),
        apiFetch<BookmarkItem[]>("/api/v1/bookmarks"),
      ]);
      setError("");
      setNotes(n || []);
      setTopics(t || []);
      setFiles(f || []);
      setBookmarks(b || []);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to load notes");
    } finally {
      setLoading(false);
    }
  }, [search, catFilter]);

  useEffect(() => {
    void Promise.resolve().then(loadAll);
  }, [loadAll]);

  const saveNote = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!title.trim()) return;
    if (editingId) {
      await apiFetch(`/api/v1/notes/${editingId}`, {
        method: "PATCH",
        body: JSON.stringify({
          title: title.trim(),
          topic_id: topicId || null,
          category,
          content_markdown: content,
        }),
      });
    } else {
      await apiFetch("/api/v1/notes", {
        method: "POST",
        body: JSON.stringify({
          title: title.trim(),
          topic_id: topicId || null,
          category,
          content_markdown: content,
        }),
      });
    }
    setEditingId("");
    setTitle("");
    setContent("");
    await loadAll();
  };

  const deleteNote = async (id: string) => {
    await apiFetch(`/api/v1/notes/${id}`, { method: "DELETE" });
    await loadAll();
  };

  const togglePin = async (n: UserNote) => {
    await apiFetch(`/api/v1/notes/${n.id}`, {
      method: "PATCH",
      body: JSON.stringify({ is_pinned: !n.is_pinned }),
    });
    await loadAll();
  };

  const handleFileUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    const fd = new FormData();
    fd.append("file", file);
    fd.append("category", uploadCat);
    if (topicId) fd.append("topic_id", topicId);
    try {
      await apiFetch("/api/v1/files", { method: "POST", body: fd });
      await loadAll();
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Upload failed");
    }
    e.target.value = "";
  };

  const downloadFile = async (f: UploadedFileMeta) => {
    const { access } = getStoredTokens();
    const res = await fetch(`${getApiBase()}/api/v1/files/${f.id}/download`, {
      headers: access ? { Authorization: `Bearer ${access}` } : {},
    });
    if (!res.ok) return;
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = f.original_filename;
    a.click();
    URL.revokeObjectURL(url);
  };

  return (
    <AppShell
      title="Personal Notes & Resources"
      breadcrumbs={[{ label: "Overview", href: "/dashboard" }, { label: "Notes" }]}
    >
      {loading ? (
        <LoadingState label="Loading notes and personal resources..." />
      ) : (
        <div className="grid gap-6 lg:grid-cols-3">
          <div className="space-y-4 lg:col-span-2">
            {error && <ErrorBanner message={error} />}

            <Card className="space-y-3">
              <h2 className="text-sm font-semibold">
                {editingId ? "Edit Note" : "Create New Note"}
              </h2>
              <form onSubmit={saveNote} className="space-y-3">
                <div className="grid gap-2 sm:grid-cols-3">
                  <Input
                    placeholder="Note title..."
                    value={title}
                    onChange={(e) => setTitle(e.target.value)}
                    required
                  />
                  <Select value={topicId} onChange={(e) => setTopicId(e.target.value)}>
                    <option value="">Attach to Topic (Optional)</option>
                    {topics.map((t) => (
                      <option key={t.id} value={t.id}>
                        {t.title}
                      </option>
                    ))}
                  </Select>
                  <Select value={category} onChange={(e) => setCategory(e.target.value)}>
                    <option value="personal_notes">Personal Notes</option>
                    <option value="ncert">NCERT Summary</option>
                    <option value="standard_books">Standard Books</option>
                    <option value="government_reports">Government Reports</option>
                    <option value="newspaper_articles">Newspaper Articles</option>
                    <option value="coaching_reference">Coaching Reference</option>
                  </Select>
                </div>
                <Textarea
                  rows={5}
                  placeholder="Write concise Markdown notes, key Articles, data points..."
                  value={content}
                  onChange={(e) => setContent(e.target.value)}
                />
                <div className="flex justify-end gap-2">
                  {editingId && (
                    <Button
                      type="button"
                      variant="secondary"
                      onClick={() => {
                        setEditingId("");
                        setTitle("");
                        setContent("");
                      }}
                    >
                      Cancel
                    </Button>
                  )}
                  <Button type="submit">
                    <Plus className="h-3.5 w-3.5" />
                    {editingId ? "Update Note" : "Save Note"}
                  </Button>
                </div>
              </form>
            </Card>

            <Card className="space-y-3">
              <div className="flex flex-wrap gap-2">
                <div className="relative flex-1 min-w-[180px]">
                  <Search className="absolute left-2.5 top-2.5 h-4 w-4 text-[var(--muted)]" />
                  <Input
                    placeholder="Search notes..."
                    value={search}
                    onChange={(e) => setSearch(e.target.value)}
                    className="pl-8"
                  />
                </div>
                <Select
                  value={catFilter}
                  onChange={(e) => setCatFilter(e.target.value)}
                  className="w-48"
                >
                  <option value="">All Categories</option>
                  <option value="personal_notes">Personal Notes</option>
                  <option value="ncert">NCERT Summary</option>
                  <option value="standard_books">Standard Books</option>
                  <option value="government_reports">Government Reports</option>
                  <option value="newspaper_articles">Newspaper Articles</option>
                  <option value="coaching_reference">Coaching Reference</option>
                </Select>
              </div>

              {notes.length === 0 ? (
                <EmptyState
                  title="No notes found"
                  description="Create your first note above or attach notes directly inside any Chapter page."
                />
              ) : (
                <div className="space-y-2.5">
                  {notes.map((n) => (
                    <div
                      key={n.id}
                      className="rounded-md border bg-[var(--surface-2)] p-3 space-y-1.5"
                    >
                      <div className="flex items-start justify-between gap-2">
                        <div>
                          <div className="flex items-center gap-2">
                            <span className="text-sm font-semibold">{n.title}</span>
                            <Badge tone="neutral">{n.category.replace("_", " ")}</Badge>
                            {n.is_pinned && <Badge tone="amber">Pinned</Badge>}
                          </div>
                          <p className="text-[11px] text-[var(--muted)]">
                            Updated {n.updated_at.slice(0, 10)}
                          </p>
                        </div>
                        <div className="flex items-center gap-1">
                          <Button
                            size="sm"
                            variant="ghost"
                            onClick={() => togglePin(n)}
                            title="Pin note"
                          >
                            <Pin className="h-3.5 w-3.5" />
                          </Button>
                          <Button
                            size="sm"
                            variant="ghost"
                            onClick={() => {
                              setEditingId(n.id);
                              setTitle(n.title);
                              setTopicId(n.topic_id || "");
                              setCategory(n.category);
                              setContent(n.content_markdown);
                            }}
                          >
                            Edit
                          </Button>
                          <Button
                            size="sm"
                            variant="ghost"
                            onClick={() => deleteNote(n.id)}
                          >
                            <Trash2 className="h-3.5 w-3.5 text-red-400" />
                          </Button>
                        </div>
                      </div>
                      <p className="text-xs text-[var(--muted)] whitespace-pre-line">
                        {n.content_markdown}
                      </p>
                    </div>
                  ))}
                </div>
              )}
            </Card>
          </div>

          {/* Right rail: Private File Uploads & Bookmarks */}
          <div className="space-y-4">
            <Card className="space-y-3">
              <div className="flex items-center gap-2">
                <FileUp className="h-4 w-4 text-emerald-400" />
                <h3 className="text-sm font-semibold">Private Study Documents</h3>
              </div>
              <p className="text-xs text-[var(--muted)]">
                Upload PDF, Markdown, or TXT notes (max 10MB). Stored privately for your
                account only.
              </p>
              <Select value={uploadCat} onChange={(e) => setUploadCat(e.target.value)}>
                <option value="personal_notes">Personal Notes</option>
                <option value="government_reports">Government Report</option>
                <option value="ncert">NCERT</option>
              </Select>
              <input
                type="file"
                accept=".pdf,.md,.txt"
                onChange={handleFileUpload}
                className="block w-full text-xs text-[var(--muted)] file:mr-2 file:rounded file:border-0 file:bg-emerald-600 file:px-3 file:py-1.5 file:text-xs file:font-medium file:text-white cursor-pointer"
              />
              <div className="space-y-2 pt-2">
                {files.map((f) => (
                  <div
                    key={f.id}
                    className="flex items-center justify-between rounded border bg-[var(--surface-2)] px-2.5 py-2 text-xs"
                  >
                    <div className="min-w-0">
                      <p className="truncate font-medium">{f.original_filename}</p>
                      <p className="text-[11px] text-[var(--muted)]">
                        {Math.round(f.size_bytes / 1024)} KB · {f.category}
                      </p>
                    </div>
                    <Button
                      size="sm"
                      variant="ghost"
                      onClick={() => downloadFile(f)}
                      title="Download"
                    >
                      <Download className="h-3.5 w-3.5" />
                    </Button>
                  </div>
                ))}
              </div>
            </Card>

            <Card className="space-y-2">
              <div className="flex items-center gap-2">
                <Bookmark className="h-4 w-4 text-amber-400" />
                <h3 className="text-sm font-semibold">Bookmarks ({bookmarks.length})</h3>
              </div>
              {bookmarks.length === 0 ? (
                <p className="text-xs text-[var(--muted)]">
                  Bookmark chapters, sections, or practice questions to access them here.
                </p>
              ) : (
                bookmarks.map((b) => (
                  <div
                    key={b.id}
                    className="rounded border bg-[var(--surface-2)] p-2 text-xs"
                  >
                    <Badge tone="neutral">{b.entity_type}</Badge>
                    <p className="mt-1 font-medium">{b.label || b.entity_id}</p>
                  </div>
                ))
              )}
            </Card>
          </div>
        </div>
      )}
    </AppShell>
  );
}
