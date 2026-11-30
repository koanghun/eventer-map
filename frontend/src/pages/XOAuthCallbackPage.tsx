import { useTranslation } from 'react-i18next';
import { Loader2 } from 'lucide-react';
import { useXOAuthCallback } from '../hooks/useXOAuthCallback';

export default function XOAuthCallbackPage() {
    const { t } = useTranslation();
    useXOAuthCallback();

    return (
        <div className="min-h-screen flex items-center justify-center bg-background text-foreground p-6">
            <div className="max-w-sm w-full flex flex-col items-center text-center gap-4 p-6 rounded-2xl border border-border bg-card shadow-lg">
                <Loader2 className="w-8 h-8 animate-spin text-primary" />
                <p className="text-sm font-medium text-foreground">
                    {t('auth.processingXLogin', 'Processing X authentication...')}
                </p>
            </div>
        </div>
    );
}
