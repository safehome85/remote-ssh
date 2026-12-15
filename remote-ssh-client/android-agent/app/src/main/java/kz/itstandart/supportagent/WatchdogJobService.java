package kz.itstandart.supportagent;

import android.app.job.JobInfo;
import android.app.job.JobParameters;
import android.app.job.JobScheduler;
import android.app.job.JobService;
import android.content.ComponentName;
import android.content.Context;
import android.content.Intent;

public class WatchdogJobService extends JobService {
    private static final int JOB_ID = 4242;

    public static void schedule(Context ctx) {
        try {
            JobScheduler js = (JobScheduler) ctx.getSystemService(JOB_SCHEDULER_SERVICE);
            if (js == null) return;
            JobInfo info = new JobInfo.Builder(JOB_ID, new ComponentName(ctx, WatchdogJobService.class))
                    .setMinimumLatency(45000)
                    .setOverrideDeadline(60000)
                    .setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY)
                    .build();
            js.schedule(info);
        } catch (Exception ignored) {
        }
    }

    @Override
    public boolean onStartJob(JobParameters params) {
        try {
            if (!SupportService.sConnected) {
                Intent svc = new Intent(this, SupportService.class);
                SupportService.start(this, svc);
            }
        } catch (Exception ignored) {
        }
        schedule(this);
        jobFinished(params, false);
        return false;
    }

    @Override
    public boolean onStopJob(JobParameters params) {
        schedule(this);
        return true;
    }
}
