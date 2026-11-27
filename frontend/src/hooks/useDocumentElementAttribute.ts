import { useEffect } from 'react';

export function useDocumentElementAttribute(attribute: string, value: string): void {
    useEffect(() => {
        document.documentElement.setAttribute(attribute, value);
    }, [attribute, value]);
}
