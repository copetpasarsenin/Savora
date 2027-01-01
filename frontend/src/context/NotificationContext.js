"use client";

import React, { createContext, useContext, useState, useEffect, useCallback, useSyncExternalStore } from 'react';
import { fetchNotifications, fetchUnreadCount, markAsRead, markAllAsRead } from '@/lib/notifications';
import { getSessionUserId, subscribeSession } from '@/lib/session';

const NotificationContext = createContext();

const EMPTY = { userId: null, notifications: [], unreadCount: 0, loaded: false, error: null };

export function NotificationProvider({ children }) {
  // Akun diambil dari sesi login. null = tamu (juga saat render di server).
  const userId = useSyncExternalStore(subscribeSession, getSessionUserId, () => null);
  const [data, setData] = useState(EMPTY);

  // Data ditandai pemiliknya: setelah logout atau ganti akun, daftar lama langsung dianggap kosong.
  const current = userId !== null && data.userId === userId ? data : EMPTY;

  // Perbarui data milik userId. Jawaban yang datang setelah sesi berganti dibuang.
  const update = useCallback((change) => {
    if (getSessionUserId() !== userId) return;
    setData((prev) => {
      const own = prev.userId === userId ? prev : { ...EMPTY, userId };
      return { ...own, ...change(own) };
    });
  }, [userId]);

  const loadNotifications = useCallback(async () => {
    if (userId === null) return;
    try {
      const [notifications, unreadCount] = await Promise.all([
        fetchNotifications(userId),
        fetchUnreadCount(userId),
      ]);
      update(() => ({ notifications, unreadCount, loaded: true, error: null }));
    } catch (err) {
      console.warn('Notifikasi gagal dimuat:', err.message);
      update(() => ({ error: 'Notifikasi gagal dimuat.' }));
    }
  }, [userId, update]);

  // Muat saat login, lalu setiap 30 detik. Berhenti saat logout karena userId menjadi null.
  useEffect(() => {
    if (userId === null) return;
    queueMicrotask(loadNotifications);
    const interval = setInterval(loadNotifications, 30000);
    return () => clearInterval(interval);
  }, [userId, loadNotifications]);

  // Tampilan baru berubah setelah API berhasil.
  const handleMarkAsRead = async (notificationId) => {
    try {
      await markAsRead(notificationId);
      update((own) => ({
        notifications: own.notifications.map(n => n.id === notificationId ? { ...n, is_read: true } : n),
        unreadCount: Math.max(0, own.unreadCount - (own.notifications.some(n => n.id === notificationId && !n.is_read) ? 1 : 0)),
        error: null,
      }));
    } catch (err) {
      console.warn('Notifikasi gagal ditandai:', err.message);
      update(() => ({ error: 'Notifikasi gagal ditandai sudah dibaca.' }));
    }
  };

  const handleMarkAllAsRead = async () => {
    if (userId === null) return;
    try {
      await markAllAsRead(userId);
      update((own) => ({
        notifications: own.notifications.map(n => ({ ...n, is_read: true })),
        unreadCount: 0,
        error: null,
      }));
    } catch (err) {
      console.warn('Notifikasi gagal ditandai:', err.message);
      update(() => ({ error: 'Notifikasi gagal ditandai sudah dibaca.' }));
    }
  };

  const value = {
    notifications: current.notifications,
    unreadCount: current.unreadCount,
    loading: userId !== null && !current.loaded && !current.error,
    error: current.error,
    markAsRead: handleMarkAsRead,
    markAllAsRead: handleMarkAllAsRead,
    refresh: loadNotifications,
  };

  return (
    <NotificationContext.Provider value={value}>
      {children}
    </NotificationContext.Provider>
  );
}

export function useNotifications() {
  const context = useContext(NotificationContext);
  if (!context) {
    throw new Error('useNotifications must be used within NotificationProvider');
  }
  return context;
}
