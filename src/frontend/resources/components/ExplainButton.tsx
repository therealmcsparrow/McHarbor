// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconSparkles } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { Button } from '@resources/components/ui/Button';
import { ExplainPanel } from '@resources/components/ExplainPanel';
import { useAIExplainAvailable, type ExplainTarget } from '@resources/hooks/useAIExplain';
import { cn } from '@resources/utils/cn';

type ExplainButtonProps = { target: ExplainTarget; className?: string };

/**
 * Opens the AI explanation for one failing object. It renders nothing at all when the server has no
 * AI provider, and is disabled with the permission tooltip when the user lacks ai_assistant.use.
 */
export function ExplainButton({ target, className }: ExplainButtonProps) {
  const { t } = useTranslation('common');
  const available = useAIExplainAvailable();
  const [isOpen, setOpen] = useState(false);
  if (!available) return null;
  return (
    <>
      <Button
        variant="ghost"
        size="icon"
        className={cn('size-6', className)}
        aria-label={t('explain.button')}
        permission={PERM.AI_ASSISTANT_USE}
        onClick={() => setOpen(true)}
      >
        <IconSparkles className="size-4" aria-hidden="true" />
      </Button>
      {isOpen && <ExplainPanel target={target} open={isOpen} onOpenChange={setOpen} />}
    </>
  );
}
