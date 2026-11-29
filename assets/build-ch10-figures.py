"""第 10 章插图：图 10-1 一轮循环；图 10-2 交替推进与先计划后执行；图 10-3 进展判断与系统验收。"""
from figlib import Figure, SUB, chip


def loop_anatomy():
    f = Figure(1000, 900, '图 10-1 一轮循环：提议、校验、裁决、执行、观察',
               '中间一列是一轮循环的七个步骤：检查上限、组装上下文、模型提议、系统校验、策略裁决、执行只读工具、'
               '写入观察并判断进展，之后进入下一轮。左侧是出口：上限将要用完时停止并交出观察；完成请求转入系统验收，'
               '通过则交付报告，未通过则沿最左侧虚线退回第 7 步，写成观察；第 3 步的求助请求和第 5 步的写操作都停在人工关口；'
               '连续三步无进展时停止并交接。右侧虚线表示校验失败和策略拒绝都写成观察，循环继续。',
               label='图 10-1｜一轮循环：模型只提议，其余各步由运行时完成')
    X, W, H, GAP, Y0 = 330, 360, 70, 28, 96
    steps = [('检查上限', '步数、Token、时间', 'code'), ('组装上下文', '目标、观察、剩余预算', 'code'),
             ('模型提议', '工具、完成或求助', 'model'), ('系统校验', '工具、参数、取值范围', 'code'),
             ('策略裁决', '范围、写操作、重复、配额', 'code'), ('执行只读工具', '超时重试；失败也写成观察', 'external'),
             ('写入观察', '编号、状态、新增事实', 'state')]
    cs = []
    for i, (t, l, kind) in enumerate(steps):
        cs.append(f.card(X, Y0 + i * (H + GAP), W, t, [l], kind=kind, h=H, badge=i + 1, align='left', tsize=18))
    for p, q in zip(cs, cs[1:]):
        f.arrow((X + W / 2, p['b'] + 4), (X + W / 2, q['y'] - 8), style='main')
    # 左侧出口
    LX, LW = 50, 210
    e1 = f.card(LX, cs[0]['cy'] - 40, LW, '停止并交出观察', ['预算或时间将用完'], kind='risk', h=80, tsize=18)
    f.arrow((X - 4, cs[0]['cy']), (e1['r'] + 8, cs[0]['cy']), style='fail')
    e3 = f.card(LX, cs[2]['cy'] - 50, LW, '系统验收', ['通过：交付报告', '未通过：退回为观察'], kind='code', h=100, tsize=18)
    f.arrow((X - 4, cs[2]['cy']), (e3['r'] + 8, cs[2]['cy']), style='main')
    f.pill((e3['r'] + X) / 2, cs[2]['cy'] - 14, '完成')
    e5 = f.card(LX, cs[4]['cy'] - 50, LW, '人工关口', ['写操作：交出待批动作', '求助：交出问题'], kind='human', h=100,
                tsize=18)
    f.arrow((X - 4, cs[4]['cy']), (e5['r'] + 8, cs[4]['cy']), style='fail')
    f.pill((e5['r'] + X) / 2, cs[4]['cy'] + 20, '写', color='#dc2626')
    e7 = f.card(LX, cs[6]['cy'] - 40, LW, '停止并交接', ['连续 3 步无进展'], kind='risk', h=80, tsize=18)
    f.arrow((X - 4, cs[6]['cy']), (e7['r'] + 8, cs[6]['cy']), style='fail')
    for a, b in ((e1, e3), (e3, e5), (e5, e7)):
        assert a['b'] + 10 < b['y'], '左侧出口重叠'
    # 第 3 步的求助请求：沿左侧卡片与中间列之间的竖线进入人工关口
    xa, ya, yb = (e5['r'] + X) / 2, cs[2]['cy'] + 22, e5['y'] + 24
    f.arrow((X - 4, ya), (xa, ya), (xa, yb), (e5['r'] + 8, yb), style='fail', rounded=8,
            towards=(e5['cx'], e5['cy']))
    f.pill(xa, (cs[3]['cy'] + e5['y']) / 2 + 2, '求助', color='#dc2626')
    assert cs[2]['cy'] + 14 < ya < cs[2]['b'] and e5['y'] < yb < cs[4]['cy'] - 14, '求助箭头应从第 3 步出发、落在人工关口上部'
    # 验收未通过：退回为观察，沿最左侧竖线回到第 7 步底边
    xr, yr, xin = 26, cs[6]['b'] + 34, X + 60
    f.arrow((e3['x'] - 4, e3['cy'] + 24), (xr, e3['cy'] + 24), (xr, yr), (xin, yr), (xin, cs[6]['b'] + 8),
            style='fail', rounded=8, towards=(cs[6]['cx'], cs[6]['cy']))
    f.pill((e7['cx'] + 0), yr, '未通过：退回为观察', color='#dc2626')
    assert e7['b'] + 10 < yr - 13, '退回线不应压住左下出口'
    # 右侧：失败写成观察；下一轮
    R = X + W
    in5, in4, out = cs[6]['y'] + 20, cs[6]['y'] + 40, cs[6]['y'] + 60   # 进入与离开第 7 步右边的位置
    x5, x4, xl = R + 70, R + 140, R + 230
    f.arrow((R + 4, cs[4]['cy']), (x5, cs[4]['cy']), (x5, in5), (R + 8, in5), style='fail', rounded=8,
            towards=(cs[6]['cx'], cs[6]['cy']))
    f.arrow((R + 4, cs[3]['cy']), (x4, cs[3]['cy']), (x4, in4), (R + 8, in4), style='fail', rounded=8,
            towards=(cs[6]['cx'], cs[6]['cy']))
    f.pill(R + 36, cs[4]['cy'] - 12, '拒绝', color='#dc2626')
    f.pill(R + 70, cs[3]['cy'] - 12, '无效', color='#dc2626')
    assert cs[6]['y'] < in5 < in4 < out < cs[6]['b'], '三支箭头都应落在第 7 步的右边上'
    assert x5 < x4 < xl < 990, '右侧竖线应由内向外排列且不出画布'
    f.arrow((R + 4, out), (xl, out), (xl, cs[0]['cy']), (R + 8, cs[0]['cy']), style='loop', rounded=10,
            towards=(cs[0]['cx'], cs[0]['cy']))
    f.pill(xl, (cs[0]['cy'] + out) / 2, '下一轮')
    f.legend(36, 842, ['code', 'model', 'external', 'state', 'human', 'risk'])
    f.legend(36, 872, [], extra=[('main', '处理顺序'), ('loop', '进入下一轮'), ('fail', '拦下、退出或写成观察')],
             neutral=False)
    f.save('10-loop-anatomy.svg')


def react_vs_plan():
    f = Figure(1000, 742, '图 10-2 交替推进与先计划后执行',
               '上半部分是交替推进（ReAct 式）：模型提议，工具执行，观察写回，再回到模型，直到提交完成；'
               '每一步都能利用刚得到的观察，模型调用次数随步数增加。下半部分是先计划后执行（ReWOO 式）：'
               '规划者一次写出带占位的计划，执行者按计划调用工具，互不依赖的调用可以并行，求解者汇总证据给出答案；'
               '规划时看不到观察。下方虚线回路是常见的扩展做法：执行结果与计划不符时重新规划；ReWOO 论文本身没有这一步。',
               label='图 10-2｜交替推进与先计划后执行：观察在什么时候影响下一步')
    GY1 = 96
    f.group(24, GY1, 952, 230, '交替推进（ReAct 式）', kind='neutral', dashed=False)
    seq = [('模型', '提议 1', 'model'), ('工具', '查询 1', 'external'), ('观察', 'O1', 'state'),
           ('模型', '提议 2', 'model'), ('工具', '查询 2', 'external'), ('观察', 'O2', 'state'),
           ('模型', '完成', 'model')]
    W, GAP, X0 = 108, 26, 46
    cs = [f.card(X0 + i * (W + GAP), GY1 + 40, W, t, [l], kind=k, h=80, tsize=18) for i, (t, l, k) in enumerate(seq)]
    assert cs[-1]['r'] < 960, '序列超出分组'
    for p, q in zip(cs, cs[1:]):
        f.arrow((p['r'] + 4, p['cy']), (q['x'] - 8, q['cy']), style='main')
    f.text(46, GY1 + 162, '每次工具调用后都回到模型：下一步可以利用刚得到的观察。', 17, SUB, maxw=900)
    f.text(46, GY1 + 192, '模型调用次数随步数增加，每次都带着更长的历史。', 17, SUB, maxw=900)
    GY2 = 376
    f.group(24, GY2, 952, 282, '先计划后执行（ReWOO 式）', kind='neutral', dashed=False)
    plan = f.card(46, GY2 + 40, 200, '规划', ['一次写出计划', '#E1、#E2、#E3'], kind='model', h=150, tsize=18)
    ex = [f.card(340, GY2 + 40 + i * 52, 210, f'执行 #E{i + 1}', kind='external', h=46, tsize=18) for i in range(3)]
    solve = f.card(644, GY2 + 40, 200, '求解', ['计划与证据', '汇总为答案'], kind='model', h=150, tsize=18)
    for e in ex:
        assert plan['y'] < e['cy'] < plan['b'] and solve['y'] < e['cy'] < solve['b'], '执行卡片应与两侧卡片对齐'
        f.arrow((plan['r'] + 4, e['cy']), (e['x'] - 8, e['cy']), style='main')
        f.arrow((e['r'] + 4, e['cy']), (solve['x'] - 8, e['cy']), style='main')
    ans = chip(f, 878, solve['cy'] - 20, '答案', kind='state', w=76)
    f.arrow((solve['r'] + 4, solve['cy']), (ans['x'] - 8, solve['cy']), style='main')
    ry = plan['b'] + 34
    f.arrow((solve['cx'], solve['b'] + 4), (solve['cx'], ry), (plan['cx'], ry), (plan['cx'], plan['b'] + 8),
            style='loop', rounded=10, towards=(plan['cx'], plan['cy']))
    f.pill((plan['cx'] + solve['cx']) / 2, ry + 6, '扩展做法：结果与计划不符时重新规划')
    f.text(46, GY2 + 264, '模型只在规划和求解时调用，互不依赖的调用可以并行；规划时看不到观察。', 17, SUB, maxw=900)
    f.legend(36, 690, ['model', 'external', 'state'])
    f.legend(36, 720, [], extra=[('main', '处理顺序'), ('loop', '重新规划（扩展做法，非 ReWOO 原文）')], neutral=False)
    f.save('10-react-vs-plan.svg')


def progress_acceptance():
    f = Figure(1000, 1014, '图 10-3 进展判断与系统验收',
               '上半部分：每一步之后检查本步观察是否新增了任务此前没有的事实；有则无进展计数清零并继续，'
               '没有则计数加一，连续三步没有进展时停止并交出观察。重复、拒绝、无效、空结果、错误和被退回的完成都不算进展。'
               '下半部分：模型提交完成请求后，系统同时检查四项：每条陈述有证据、证据是本次运行中成功的观察、'
               '至少有一条确认的发现或已排除的方向、任务要求的事实齐全；四项结果汇总，全部通过才交付报告。'
               '有任一项未通过时把全部未通过的原因写成观察退回，循环继续；第二次退回时停止并交给人工。',
               label='图 10-3｜进展判断与系统验收：何时继续，何时停止，何时算完成')
    GY = 96
    f.group(24, GY, 952, 258, '每一步之后：进展判断', kind='state')
    obs = f.card(50, GY + 36, 190, '本步观察', ['新增了哪些事实'], kind='state', h=80, tsize=18)
    dec = f.card(300, GY + 36, 200, '有新增事实？', ['与任务已有事实比较'], kind='code', h=80, tsize=18)
    yes = f.card(600, GY + 36, 220, '计数清零', ['继续下一轮'], kind='code', h=80, tsize=18)
    inc = f.card(300, GY + 156, 200, '计数加一', ['未到 3 次：继续'], kind='code', h=80, tsize=18)
    stop = f.card(600, GY + 156, 220, '停止并交接', ['连续 3 步无进展'], kind='risk', h=80, tsize=18)
    f.arrow((obs['r'] + 4, obs['cy']), (dec['x'] - 8, dec['cy']), style='main')
    f.arrow((dec['r'] + 4, dec['cy']), (yes['x'] - 8, yes['cy']), style='main', label='是', at=(550, dec['cy'] - 12))
    f.arrow((dec['cx'], dec['b'] + 4), (inc['cx'], inc['y'] - 8), style='fail', label='否',
            at=(dec['cx'] + 24, (dec['b'] + inc['y']) / 2 + 6), anchor='start')
    f.arrow((inc['r'] + 4, inc['cy']), (stop['x'] - 8, stop['cy']), style='fail', label='第 3 次',
            at=(550, inc['cy'] - 12))
    f.text(40, GY + 292, '不算进展：重复执行、被拒绝、校验失败、空结果、工具错误、完成被退回。', 17, SUB, maxw=920)
    GY2 = 450
    f.group(24, GY2, 952, 472, '收到完成请求：系统验收', kind='code')
    checks = ['1 每条陈述都有证据', '2 证据是本次成功的观察', '3 至少一条发现或已排除', '4 任务要求的事实齐全']
    CY0, CH, CG = GY2 + 44, 48, 14
    span = len(checks) * CH + (len(checks) - 1) * CG
    cc = [f.card(250, CY0 + i * (CH + CG), 280, s, kind='code', h=CH, tsize=18, align='left', badge=None)
          for i, s in enumerate(checks)]
    req = f.card(40, CY0 + span / 2 - 45, 130, '完成请求', ['陈述带证据'], kind='model', h=90, tsize=18, pad=12)
    bx = (req['r'] + cc[0]['x']) / 2
    for c in cc:   # 同时检查四项
        f.arrow((req['r'] + 4, req['cy']), (bx, req['cy']), (bx, c['cy']), (c['x'] - 8, c['cy']), style='main',
                rounded=8, towards=(c['cx'], c['cy']))
    agg = f.card(600, CY0, 150, '汇总', ['四项都检查', '原因一并收集'], kind='code', h=span, tsize=18)
    for c in cc:
        f.arrow((c['r'] + 4, c['cy']), (agg['x'] - 8, c['cy']), style='main')
    ok = chip(f, 846, agg['y'] + 34, '交付报告', kind='human', w=100)
    f.arrow((agg['r'] + 4, ok['cy']), (ok['x'] - 8, ok['cy']), style='main', towards=(ok['cx'], ok['cy']))
    f.pill((agg['r'] + ok['x']) / 2, ok['y'] - 14, '全部通过')
    assert ok['r'] < 966, '“交付报告”超出分组'
    back = f.card(560, agg['b'] + 36, 400, '退回：原因写成观察，循环继续', kind='risk', h=56, tsize=18)
    f.arrow((agg['cx'], agg['b'] + 4), (agg['cx'], back['y'] - 8), style='fail')
    f.pill(agg['cx'] + 16, (agg['b'] + back['y']) / 2 + 2, '有未通过', color='#dc2626', anchor='start')
    end = f.card(560, back['b'] + 30, 400, '第 2 次退回：停止，交给人工', kind='risk', h=56, tsize=18)
    f.arrow((agg['cx'], back['b'] + 4), (agg['cx'], end['y'] - 8), style='fail')
    assert end['b'] + 10 < GY2 + 472, '验收分组高度不足'
    f.text(48, back['cy'] + 6, '四项同时检查，不在第一项失败时就停：', 17, SUB)
    f.text(48, back['cy'] + 32, '模型一次看到全部退回原因。', 17, SUB)
    f.text(48, end['cy'] + 20, '程序检查是必要条件；陈述是否成立仍需语义判定。', 17, SUB, maxw=500)
    f.legend(36, 954, ['model', 'code', 'state', 'human', 'risk'])
    f.legend(36, 984, [], extra=[('main', '处理顺序'), ('fail', '否：计数或退回')], neutral=False)
    f.save('10-progress-acceptance.svg')


if __name__ == '__main__':
    loop_anatomy()
    react_vs_plan()
    progress_acceptance()
