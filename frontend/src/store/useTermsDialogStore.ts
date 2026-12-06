import { create } from 'zustand';

interface TermsDialogState {
    isOpen: boolean;
    setOpen: (open: boolean) => void;
}

export const useTermsDialogStore = create<TermsDialogState>((set) => ({
    isOpen: false,
    setOpen: (open) => set({ isOpen: open }),
}));
