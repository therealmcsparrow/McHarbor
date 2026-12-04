// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Tabs, TabsList, TabsTrigger } from '@resources/components/ui/Tabs';
import { useNavParam } from '../nav';
import { PodsView } from './PodsView';
import { QuadletsView } from './QuadletsView';

type View = 'pods' | 'quadlets';

export default function PodmanPage() {
  const { t } = useTranslation('podman');
  const linked: View = useNavParam('view') === 'quadlets' ? 'quadlets' : 'pods';
  const [view, setView] = useState<View>(linked);
  // A palette link arrives through onNavigate while the page stays mounted, so the tab
  // follows each new ?view= value, as the pod filter follows ?pod=.
  const [seenLinked, setSeenLinked] = useState(linked);
  if (linked !== seenLinked) {
    setSeenLinked(linked);
    setView(linked);
  }
  return (
    <div className="flex h-full min-h-0 flex-col">
      <Tabs
        className="px-5 pt-3"
        value={view}
        onValueChange={(next) => setView(next === 'quadlets' ? 'quadlets' : 'pods')}
      >
        <TabsList>
          <TabsTrigger value="pods">{t('tabs.pods')}</TabsTrigger>
          <TabsTrigger value="quadlets">{t('tabs.quadlets')}</TabsTrigger>
        </TabsList>
      </Tabs>
      <div className="min-h-0 flex-1">{view === 'pods' ? <PodsView /> : <QuadletsView />}</div>
    </div>
  );
}
