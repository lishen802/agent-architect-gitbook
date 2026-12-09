"""第 18 章插图：图 18-1 发布说明的生成与发布链路；图 18-2 一条条目的三类检查；图 18-3 批准绑定版本与渠道。"""
from figlib import Figure, chip


def pipeline():
    f = Figure(1000, 1132, '图 18-1 发布说明的生成与发布链路',
               '主路径自上而下：从代码托管、问题跟踪与安全公告读取本版本的变更记录；规则程序选出可以公开的变更，'
               '排除内部变更与公告尚未公开的安全修复；受控模型调用按栏目写条目，每条带依据的变更编号；系统校验检查依据、栏目、覆盖、'
               '数字出处、文字格式、内部信息与承诺用语；编辑对照变更记录审阅意思、可读性与风格，改动后重新校验；发布负责人批准，批准绑定摘要与渠道；'
               '发布服务先重新校验，再按批准的渠道发布。右侧是旁路：模板基线不用模型，按变更类型分栏并照录标题；内部信息与未公开的安全问题被拦截；'
               '依据不成立、遗漏与数字无出处须改正，两者都沿虚线退回编辑审阅；批准之后的任何修改都撤销批准；'
               '第二阶段，模型为每晚构建生成、无人改动、不含安全条目且通过全部校验的说明，可以按规则自动发布到内部更新日志。',
               label='图 18-1｜发布说明链路：模型写条目，系统核对出处，编辑与发布负责人各负其责')
    LX, LW, RX, RW = 80, 420, 580, 384
    steps = [
        ('读取变更记录', ['合并请求、问题、安全公告状态'], 'external', 80),
        ('选出可公开的变更', ['排除内部变更与未公开的安全修复'], 'code', 80),
        ('受控模型调用', ['按栏目写条目', '每条带依据的变更编号'], 'model', 96),
        ('系统校验', ['依据、栏目、覆盖、数字出处', '格式、内部信息、承诺用语、用词与长度'], 'code', 96),
        ('编辑审阅', ['对照变更记录核对意思', '可读性与风格；写明改动原因'], 'human', 96),
        ('发布负责人批准', ['批准绑定摘要与渠道', '改过草稿的人不能批准'], 'human', 96),
        ('发布服务', ['先重新校验，只按批准的渠道发布'], 'external', 80),
    ]
    S = []
    y = 84
    for i, (t, lines, kind, h) in enumerate(steps):
        S.append(f.card(LX, y, LW, t, lines, kind=kind, h=h, badge=i + 1, align='left'))
        y = S[-1]['b'] + 44
    for a, b in zip(S, S[1:]):
        f.arrow((a['cx'], a['b'] + 4), (b['cx'], b['y'] - 6), style='main', towards=(b['cx'], b['cy']))
    side = [
        (1, '模板基线：不用模型', ['按变更类型分栏，照录标题', '事实安全，读者难以直接使用'], 'neutral', True, 'flow'),
        (3, '拦截与须改正', ['格式、内部信息、未公开公告：拦截', '依据、遗漏、数字出处：须改正'], 'risk', False, 'fail'),
        (5, '批准之后又有修改', ['任何修改都撤销原批准', '由没改过的人按新摘要批准'], 'risk', False, 'fail'),
        (6, '第二阶段：内部更新日志', ['模型为每晚构建生成，无人写过或改过', '校验通过、无安全条目；批准人 policy'], 'code', True, 'flow'),
    ]
    C = {}
    for idx, t, lines, kind, dashed, style in side:
        m = S[idx]
        c = f.card(RX, m['cy'] - 48, RW, t, lines, kind=kind, h=96, dashed=dashed)
        f.arrow((m['r'] + 4, m['cy']), (c['x'] - 6, m['cy']), style=style, towards=(c['cx'], c['cy']))
        C[idx] = c
    # 拦截与须改正的问题退回编辑审阅
    c3, s5 = C[3], S[4]
    bx = c3['x'] + 60
    f.arrow((bx, c3['b'] + 4), (bx, s5['cy']), (s5['r'] + 6, s5['cy']), style='fail', towards=(s5['cx'], s5['cy']))
    f.pill(bx + 12, (c3['b'] + s5['cy']) / 2 + 6, '退回编辑', '#dc2626', anchor='start')
    s4, s5 = S[3], S[4]
    f.arrow((s5['x'] - 4, s5['cy']), (50, s5['cy']), (50, s4['cy']), (s4['x'] - 6, s4['cy']), style='loop',
            towards=(s4['cx'], s4['cy']))
    f.pill(50, (s4['cy'] + s5['cy']) / 2 + 6, '改动', anchor='middle')
    f.text(36, S[-1]['b'] + 44, '模型只写文字与依据编号；能不能公开、写得对不对、发不发，分别由规则、编辑与发布负责人回答。', 17, '#475569')
    f.legend(36, S[-1]['b'] + 86, ['external', 'model', 'code', 'human', 'risk'])
    f.legend(36, S[-1]['b'] + 116, [], extra=[('main', '主路径'), ('loop', '改动后重新校验'), ('fail', '拦截、退回与失效')],
             neutral=False)
    f.save('18-pipeline.svg')
    return S[-1]['b'] + 140


def three_checks():
    f = Figure(1000, 1150, '图 18-2 一条条目的三类检查',
               '以并行上传这一条为例：文字写明默认并发数 4、可在 1 到 16 之间调整、1 GB 文件上传耗时下降约 35%，依据为变更 #418。'
               '左列是系统校验能判定的事项：编号存在且属于本版本，栏目与变更类型一致，每个数字都出现在被引用的记录中，'
               '没有内部代号与未公开的公告编号，没有承诺用语；不通过时按拦截或须改正处理。中列是编辑判断的事项：意思是否与记录一致、'
               '读者能否照着做、语气与详略；用词与长度的提示只供参考。右列是发布负责人决定的事项：这个版本能否对外、发哪些渠道。'
               '底部的例子把“不修改远端”写成“直接修改远端”，依据与数字都对得上，系统校验报不出来，只能由编辑发现。',
               label='图 18-2｜事实出处交给规则，意思与可用性交给编辑，能否发布交给负责人')
    top = f.card(36, 76, 928, '条目：上传改为并行执行，默认并发数为 4，可用 --parallel 在 1 到 16 之间调整；',
                 ['内部基准中 1 GB 文件的上传耗时下降约 35%。　　栏目：新功能　　依据：#418'], kind='model', h=96,
                 align='left')
    cols = [(36, 300), (350, 300), (664, 300)]
    heads = [('系统校验能判定', 'code', '确定的规则，每次结果相同'),
             ('编辑判断', 'human', '对照变更记录与读者'),
             ('发布负责人决定', 'human', '对外承担责任')]
    items = [
        [('编号存在，属于本版本', 'unknown_ref、out_of_release'),
         ('栏目与变更类型一致', 'wrong_section'),
         ('每个数字都有出处', '4、1、16、1、35% 均见于 #418'),
         ('无内部代号、未公开公告', 'internal_term、embargo'),
         ('无承诺用语', '“下个版本将支持……”')],
        [('意思与记录一致', '“不修改远端”不能写反'),
         ('读者能照着做', '升级步骤给出换算与例子'),
         ('语气、详略与术语', '用词与长度提示只供参考')],
        [('这个版本能否对外', '安全公告是否已公开'),
         ('发哪些渠道', '文档站、客户邮件分别批准')],
    ]
    Y = top['b'] + 48
    H = []
    for (x, w), (t, kind, sub) in zip(cols, heads):
        H.append(f.card(x, Y, w, t, [sub], kind=kind, h=80, strong=True))
    for (x, w), h in zip(cols, H):
        f.arrow((x + w / 2, top['b'] + 4), (x + w / 2, h['y'] - 6), style='flow', towards=(h['cx'], h['cy']))
    bottoms = []
    for (x, w), col, kind in zip(cols, items, ['code', 'neutral', 'neutral']):
        y = H[0]['b'] + 22
        for t, sub in col:
            c = f.card(x, y, w, t, [sub], kind=kind, h=76, tsize=18, shadow=False)
            y = c['b'] + 14
        bottoms.append(y)
    yb = max(bottoms) + 10
    out = [
        (cols[0], '拦截或须改正', ['block：删改后才能继续', 'fact：改正后才能批准'], 'risk'),
        (cols[1], '改动并写明原因', ['改动后重新校验', '风格提示不阻止批准'], 'human'),
        (cols[2], '批准记录', ['绑定摘要与渠道', '改过草稿的人不能批准'], 'state'),
    ]
    O = []
    for (x, w), t, lines, kind in out:
        O.append(f.card(x, yb + 40, w, t, lines, kind=kind, h=96))
    for (x, w), b, o in zip(cols, bottoms, O):
        f.arrow((x + w / 2, b - 10), (x + w / 2, o['y'] - 6), style='main', towards=(o['cx'], o['cy']))
    ex = f.card(36, O[0]['b'] + 30, 928, '只有编辑能发现的错误：“预演一次部署，并直接把变更应用到远端环境。”依据 #412',
                ['编号、栏目、数字都对得上，系统校验结果为空；#412 写的是“只输出计划变更，不写远端”。'],
                kind='risk', h=86, dashed=True, align='left', tsize=18)
    f.legend(36, ex['b'] + 44, ['model', 'code', 'human', 'state', 'risk'])
    f.legend(36, ex['b'] + 74, [], extra=[('flow', '同一条目分三类检查'), ('main', '检查的结果')], neutral=False)
    f.save('18-three-checks.svg')
    return ex['b'] + 98


def approval_binding():
    f = Figure(1000, 802, '图 18-3 批准绑定版本与渠道',
               '上排是一份草稿的状态：含内部信息或未公开安全问题时为拦截，依据或覆盖有问题时为须改正，改好后进入待审阅；'
               '发布负责人按摘要与渠道批准后为已批准；发布服务按渠道发布。批准之后的任何修改都撤销批准，回到待审阅；摘要覆盖文字、栏目与依据编号。'
               '中部是两类批准：对外渠道（文档站、客户邮件）由没有改过草稿的发布负责人批准；内部更新日志在第二阶段可以由规则批准，'
               '条件是模型为每晚构建生成、无人写过或改过、校验全部通过、无安全条目，批准人记为 policy，范围只有内部渠道。'
               '两类批准分别经“人工批准”“规则批准”两条箭头进入发布服务。'
               '底部是发布服务，先按当前变更记录重新校验，再做四项核对：批准存在，状态为已批准，摘要与当前内容一致，渠道在批准范围内；同一摘要向同一渠道只发送一次。',
               label='图 18-3｜批准针对“这些条目与依据发到这些渠道”，任何修改都要重新批准')
    y0 = 92
    b1 = chip(f, 36, y0, '拦截 blocked', 'risk', w=180, h=48)
    b2 = chip(f, 36, y0 + 72, '须改正 needs_fix', 'risk', w=180, h=48)
    r = f.card(286, y0 + 18, 200, '待审阅', ['ready_for_review'], kind='state', h=86, strong=True)
    a = f.card(546, y0 + 18, 190, '已批准', ['摘要＋渠道'], kind='human', h=86, strong=True)
    p = f.card(796, y0 + 18, 168, '已发布', ['渠道@摘要'], kind='external', h=86, strong=True)
    for c in (b1, b2):
        f.arrow((c['r'] + 4, c['cy']), (r['x'] - 6, r['cy'] + (c['cy'] - r['cy']) * 0.4), style='flow',
                towards=(r['cx'], r['cy']))
    f.arrow((r['r'] + 4, r['cy']), (a['x'] - 6, a['cy']), style='main', towards=(a['cx'], a['cy']))
    f.arrow((a['r'] + 4, a['cy']), (p['x'] - 6, p['cy']), style='main', towards=(p['cx'], p['cy']))
    f.pill(126, y0 + 152, '删改后重新校验', anchor='middle')
    f.arrow((a['cx'], a['b'] + 4), (a['cx'], a['b'] + 50), (r['cx'], a['b'] + 50), (r['cx'], r['b'] + 6),
            style='fail', towards=(r['cx'], r['cy']))
    f.pill((a['cx'] + r['cx']) / 2, a['b'] + 56, '任何修改：撤销批准，回到待审阅', '#dc2626', anchor='middle')
    gy = a['b'] + 120
    f.group(36, gy, 928, 180, '两类批准', kind='state')
    ext = f.card(60, gy + 34, 430, '对外渠道：docs、email', ['发布负责人批准，逐个渠道列明',
                                                        '改过这份草稿的人不能批准', '只剩风格提示时可以批准'],
                 kind='human', h=120, align='left')
    inn = f.card(510, gy + 34, 430, '内部渠道：internal（第二阶段）', ['模型为每晚构建生成，无人写过或改过',
                                                                '校验通过、无安全条目；批准人 policy',
                                                                '范围只有 internal，发 docs 被拒绝'],
                 kind='code', h=120, align='left', dashed=True)
    pub = f.card(36, gy + 268, 928, '发布服务：先重新校验，再做四项核对', ['① 有批准记录　② 状态为已批准　③ 批准的摘要与当前内容一致　④ 渠道在批准范围内',
                                                  '两类批准写入同一种记录（批准人、摘要、渠道）；同一摘要同一渠道只发送一次'],
                 kind='external', h=100)
    mid = (ext['b'] + pub['y']) / 2 + 6
    f.arrow((ext['cx'], ext['b'] + 4), (ext['cx'], pub['y'] - 6), style='main', towards=(ext['cx'], pub['cy']))
    f.pill(ext['cx'] + 14, mid, '人工批准', anchor='start')
    f.arrow((inn['cx'], inn['b'] + 4), (inn['cx'], pub['y'] - 6), style='flow', towards=(inn['cx'], pub['cy']))
    f.pill(inn['cx'] + 14, mid, '规则批准', anchor='start')
    f.legend(36, pub['b'] + 44, ['code', 'external', 'human', 'state', 'risk'])
    f.legend(36, pub['b'] + 74, [], extra=[('main', '主路径'), ('flow', '进入与规则路径'), ('fail', '批准失效')],
             neutral=False)
    f.save('18-approval-binding.svg')
    return pub['b'] + 98


if __name__ == '__main__':
    for fn in (pipeline, three_checks, approval_binding):
        need = fn()
        print('  content bottom', round(need))
